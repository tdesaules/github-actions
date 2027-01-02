// Run inside the maintenance image. No repository token or remote Git access.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { GlobalConfig } from "/usr/local/renovate/dist/config/global.js";
import { initRepo, syncGit } from "/usr/local/renovate/dist/util/git/index.js";
import { extractPackageFile, updateArtifacts } from "/usr/local/renovate/dist/modules/manager/mise/index.js";

const baseDir = mkdtempSync("/tmp/lock-test-");
const localDir = `${baseDir}/repo`;
const file = "tools/mise.toml";
const git = (...args) => execFileSync("git", args, {cwd: localDir, stdio: "pipe"});
try {
  mkdirSync(`${localDir}/tools`, { recursive: true });
  const before = '[tools]\nnode = "26.15.0"\n';
  writeFileSync(`${localDir}/${file}`, before);
  writeFileSync(`${localDir}/tools/mise.lock`, 'lockfile_version = 5\n[[tools.node]]\nversion = "26.15.0"\nbackend = "core:node"\n');
  git("init", "-q", "-b", "main");
  git("add", "tools");
  git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "fixture");
  git("clone", "--bare", ".", `${baseDir}/origin`);
  git("remote", "add", "origin", `${baseDir}/origin`);
  GlobalConfig.set({baseDir, localDir, cacheDir: `${baseDir}/cache`, platform: "github",
    allowedUnsafeExecutions: [], binarySource: "global", allowScripts: false});
  await initRepo({url: `${baseDir}/origin`, currentBranch: "main"});
  await syncGit();
  const result = await extractPackageFile(before, file);
  assert.deepEqual(result.lockFiles, ["tools/mise.lock"]);
  const updates = await updateArtifacts({
    packageFileName: file, updatedDeps: result.deps,
    newPackageFileContent: before.replace("26.15.0", "26.15.1"), config: {},
  });
  const lock = updates?.find(item => item.file?.path === "tools/mise.lock")?.file.contents;
  assert.ok(lock, JSON.stringify(updates));
  assert.match(lock, /version = "26\.15\.1"/);
  assert.match(lock, /checksum = "sha256:[0-9a-f]{64}"/);
  assert.match(lock, /https:\/\/nodejs\.org\/dist\/v26\.15\.1\//);
  console.log("Renovate refreshed the version, archive URL and checksum in tools/mise.lock");
} finally {
  rmSync(baseDir, {recursive: true, force: true});
}
