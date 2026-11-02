import { existsSync } from 'node:fs';
import * as path from 'node:path';

const CONFIG_FILE_NAME = 'pahcer_config.toml';

/**
 * Resolves the pahcer workspace root for a directory: the nearest ancestor (or the directory
 * itself) that contains `pahcer_config.toml`. A directory that has no config anywhere above it is
 * its own root, so the UI can offer to initialize it.
 */
export function resolveWorkspaceRoot(directory: string): string {
  const start = path.resolve(directory);
  for (let current = start; ; current = path.dirname(current)) {
    if (existsSync(path.join(current, CONFIG_FILE_NAME))) {
      return current;
    }
    if (path.dirname(current) === current) {
      return start;
    }
  }
}
