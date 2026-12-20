#!/usr/bin/env node
const { spawnSync } = require('node:child_process');
const { join, resolve } = require('node:path');

const usage = `Usage: expo-tsnet build <ios|android|all> [Go package directory]...

Rebuilds the native library from source, replacing the prebuilt one in node_modules. Go packages
given here are built into it.`;

const [command, platform, ...packages] = process.argv.slice(2);
if (command !== 'build' || !['ios', 'android', 'all'].includes(platform)) {
  console.error(usage);
  process.exit(1);
}

const { status, error } = spawnSync(
  join(__dirname, '../go/build.sh'),
  [platform, ...packages.map((path) => resolve(path))],
  { stdio: 'inherit' },
);
if (error) {
  console.error(error.message);
}
process.exit(status ?? 1);
