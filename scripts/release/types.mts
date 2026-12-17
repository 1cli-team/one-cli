import type { Plan, Release, Tag } from "../release-rules.mts";

export type State = { master: string; tags: Tag[]; releases: Release[] };
export type Build = {
  schema: "one-cli/release-build/v1";
  plan: Plan;
  source: string;
  config: string;
  notes: string;
  hashes: Record<string, string>;
};
