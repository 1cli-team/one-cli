import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { assets, assertDraftAssets, assertUnchangedAssets, repository } from "../release-rules.mts";
import type { Release } from "../release-rules.mts";
import { sha256File } from "../lib/files.mts";
import { downloadReleaseAssets, githubApi } from "../lib/github.mts";
import { fail, say } from "../lib/output.mts";
import { git, gitSucceeds } from "../lib/repository.mts";
import { retry } from "../lib/retry.mts";
import { shell } from "../lib/shell.mts";
import { verifyArchives } from "./build.mts";
import { syncHomebrewTap } from "./homebrew.mts";
import { revalidate, state } from "./state.mts";
import type { Build } from "./types.mts";

const run = shell({ stdio: "inherit" });

function alreadyPublished(release: Release | undefined) {
  if (!release || release.draft) return false;
  say(`Already published: ${release.html_url}`, `已完成发布：${release.html_url}`);
  return true;
}

function ensureRemoteTag(root: string, build: Build) {
  const p = build.plan;
  if (!gitSucceeds(root, "cat-file", "-e", p.sourceSha + ":services/dashboard/go.mod"))
    fail(
      "Resume a historical draft with the release tooling from its pinned commit.",
      "历史草稿请使用其固定提交中的发布工具续发。",
    );

  if (!state(root).tags.some((tag) => tag.name === p.tag)) {
    revalidate(root, p);
    const credentials = [
      "-c",
      "credential.helper=",
      "-c",
      "credential.helper=!gh auth git-credential",
    ];
    const ref = `refs/tags/${p.tag}:refs/tags/${p.tag}`;
    shell({ cwd: build.source, stdio: "inherit" })`git ${credentials} push origin ${ref}`;
  }
  const current = state(root).tags.find((tag) => tag.name === p.tag);
  if (current?.sha !== p.sourceSha || current.object !== git(build.source, "rev-parse", p.tag))
    fail(
      "The pushed tag differs from the verified build; stop.",
      "远端 tag 与已验证构建不一致，请停止发布。",
    );
}

function prepareDraft(build: Build, release: Release | undefined) {
  const notes = join(dirname(build.source), "release-notes.md");
  const downloads = readFileSync(new URL("./downloads.md", import.meta.url), "utf8").trim();
  writeFileSync(
    notes,
    `${readFileSync(build.notes, "utf8").trim()}\n\n${downloads}\n\nSource: ${build.plan.sourceSha}\n`,
  );
  if (!release) {
    const { tag, version } = build.plan;
    const title = `One ${version}`;
    run`gh release create ${tag} --repo ${repository} --verify-tag --draft --title ${title} --notes-file ${notes}`;
  }
}

function uploadCliAssets(root: string, build: Build) {
  const p = build.plan;
  let release = revalidate(root, p);
  if (!release?.draft) fail("Expected a draft release", "需要处于草稿状态的 Release");
  assertDraftAssets(release.assets.map((asset) => asset.name));
  for (const name of assets) {
    release = revalidate(root, p);
    if (!release?.draft) fail("Draft state changed during upload", "上传期间草稿状态已变化");
    const existing = release.assets.find((asset) => asset.name === name);
    if (!existing) {
      run`gh release upload ${p.tag} --repo ${repository} ${join(build.source, "dist", name)}`;
      continue;
    }
    // Resume uploads without replacing an existing, verified archive.
    if (existing.state !== "uploaded")
      fail(
        `Incomplete draft asset ${name}; inspect it before retrying.`,
        `草稿附件 ${name} 未上传完成，请检查后重试。`,
      );
    const directory = mkdtempSync(join(dirname(build.source), "existing-"));
    downloadReleaseAssets(p.tag, [name], directory);
    if (sha256File(join(directory, name)) !== build.hashes[name])
      fail(
        `Draft asset changed: ${name}; use the original build record.`,
        `草稿附件 ${name} 与本次构建不同，请使用原始构建记录。`,
      );
  }
}

function verifyUploadedAssets(root: string, build: Build) {
  const p = build.plan;
  const release = revalidate(root, p);
  if (!release?.draft)
    fail(
      "Release must remain a draft while artifacts are verified.",
      "验证附件时 Release 必须保持草稿状态。",
    );
  assertDraftAssets(
    release.assets.map((asset) => asset.name),
    true,
  );
  const directory = mkdtempSync(join(dirname(build.source), "download-"));
  downloadReleaseAssets(p.tag, assets, directory);
  for (const name of assets) {
    if (sha256File(join(directory, name)) !== build.hashes[name])
      fail(
        `Uploaded asset differs from the verified build: ${name}.`,
        `上传附件与已验证构建不一致：${name}。`,
      );
  }
  return release;
}

export function publish(root: string, build: Build) {
  verifyArchives(build);
  if (alreadyPublished(revalidate(root, build.plan))) {
    syncHomebrewTap(build);
    return;
  }
  ensureRemoteTag(root, build);
  const release = revalidate(root, build.plan);
  if (alreadyPublished(release)) {
    syncHomebrewTap(build);
    return;
  }
  prepareDraft(build, release);
  uploadCliAssets(root, build);
  const verified = verifyUploadedAssets(root, build);
  const { tag } = build.plan;
  const current = revalidate(root, build.plan);
  if (!current?.draft || current.id !== verified.id)
    fail("The draft changed during verification.", "校验期间发布草稿已变化。");
  assertUnchangedAssets(current.assets, verified.assets);
  run`gh release edit ${tag} --repo ${repository} --draft=false --latest`;
  let published: Release | undefined;
  try {
    published = retry(
      () => {
        const latest = revalidate(root, build.plan);
        if (
          !latest ||
          latest.draft ||
          latest.id !== verified.id ||
          githubApi<{ tag_name: string }>("releases/latest").tag_name !== tag
        ) {
          throw new Error("latest-not-ready");
        }
        return latest;
      },
      {
        delays: [1000, 2000, 4000, 8000],
        shouldRetry: (error) => error instanceof Error && error.message === "latest-not-ready",
        onRetry: (_error, delay, attempt) => {
          say(
            `Waiting for GitHub to reflect ${tag} as Latest (retry ${attempt}, ${delay}ms)...`,
            `等待 GitHub 更新 ${tag} 为 Latest（第 ${attempt} 次重试，${delay}ms）…`,
          );
        },
      },
    );
  } catch (error) {
    if (error instanceof Error && error.message === "latest-not-ready") {
      fail("The verified release was not published as Latest.", "已校验的版本未成为 Latest。");
    }
    throw error;
  }
  if (!published)
    fail("The verified release was not published as Latest.", "已校验的版本未成为 Latest。");
  assertUnchangedAssets(published.assets, verified.assets);
  syncHomebrewTap(build);
  say(`Published ${published.html_url}`, `发布成功 ${published.html_url}`);
}
