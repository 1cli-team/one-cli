import { rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { repository } from "../release-rules.mts";
import { fail, say } from "../lib/output.mts";
import { repositoryRoot } from "../lib/repository.mts";
import { shell } from "../lib/shell.mts";
import type { Build } from "./types.mts";

const homebrewTapRepository = "1cli-team/homebrew-tap";
const homebrewFormulaPath = "Formula/one.rb";
const homebrewBranch = "main";

type RepoFile = {
  sha: string;
  content: string;
};

function requireHash(hashes: Record<string, string>, name: string) {
  const value = hashes[name];
  if (!value)
    fail(
      `Missing SHA256 checksum for ${name} while rendering Homebrew formula.`,
      `生成 Homebrew Formula 时缺少 ${name} 的 SHA256 校验和。`,
    );
  return value;
}

export function renderHomebrewFormula(version: string, hashes: Record<string, string>) {
  const tag = `v${version}`;
  const base = `https://github.com/${repository}/releases/download/${tag}`;
  const darwinArm64 = requireHash(hashes, "one-cli_darwin_arm64.tar.gz");
  const darwinAmd64 = requireHash(hashes, "one-cli_darwin_amd64.tar.gz");
  const linuxArm64 = requireHash(hashes, "one-cli_linux_arm64.tar.gz");
  const linuxAmd64 = requireHash(hashes, "one-cli_linux_amd64.tar.gz");
  return `# typed: false
# frozen_string_literal: true

class One < Formula
  desc "AI-native polyglot workspace CLI with zero-disk secrets and local dashboard"
  homepage "https://www.1cli.dev"
  license "MIT"

  on_macos do
    on_arm do
      url "${base}/one-cli_darwin_arm64.tar.gz"
      sha256 "${darwinArm64}"
    end

    on_intel do
      url "${base}/one-cli_darwin_amd64.tar.gz"
      sha256 "${darwinAmd64}"
    end
  end

  on_linux do
    on_arm do
      url "${base}/one-cli_linux_arm64.tar.gz"
      sha256 "${linuxArm64}"
    end

    on_intel do
      url "${base}/one-cli_linux_amd64.tar.gz"
      sha256 "${linuxAmd64}"
    end
  end

  def install
    bin.install "one"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/one --version")
  end
end
`;
}

function readExistingFormula() {
  const endpoint = `repos/${homebrewTapRepository}/contents/${homebrewFormulaPath}?ref=${homebrewBranch}`;
  const result = shell({
    cwd: repositoryRoot,
    nothrow: true,
  })`gh api ${endpoint}`;
  if (!result.ok) {
    if (result.stderr.includes("404") || result.stderr.includes("Not Found")) return undefined;
    fail(
      result.stderr || `Could not read ${homebrewTapRepository}/${homebrewFormulaPath}.`,
      `无法读取 ${homebrewTapRepository}/${homebrewFormulaPath}。`,
    );
  }
  return JSON.parse(result.stdout) as RepoFile;
}

export function syncHomebrewTap(build: Build) {
  const { tag, version } = build.plan;
  const rendered = renderHomebrewFormula(version, build.hashes);
  const existing = readExistingFormula();
  if (existing) {
    const current = Buffer.from(existing.content.replaceAll("\n", ""), "base64").toString("utf8");
    if (current === rendered) {
      say(
        `Homebrew tap already up to date (${homebrewTapRepository} ${tag}).`,
        `Homebrew Tap 已是最新版本（${homebrewTapRepository} ${tag}）。`,
      );
      return;
    }
  }
  const payload = {
    message: `feat(formula): update one to ${tag}`,
    content: Buffer.from(rendered, "utf8").toString("base64"),
    branch: homebrewBranch,
    ...(existing ? { sha: existing.sha } : {}),
  };
  const payloadPath = join(dirname(build.source), "homebrew-payload.json");
  writeFileSync(payloadPath, JSON.stringify(payload));
  try {
    const endpoint = `repos/${homebrewTapRepository}/contents/${homebrewFormulaPath}`;
    shell({ cwd: repositoryRoot })`gh api --method PUT ${endpoint} --input ${payloadPath}`;
  } finally {
    rmSync(payloadPath, { force: true });
  }
  say(
    `Updated Homebrew tap ${homebrewTapRepository}/${homebrewFormulaPath} to ${tag}.`,
    `已更新 Homebrew Tap ${homebrewTapRepository}/${homebrewFormulaPath} 至 ${tag}。`,
  );
}
