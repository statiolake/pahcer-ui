import { spawn } from 'node:child_process';
import { existsSync, statSync } from 'node:fs';
import * as path from 'node:path';

const HELP = `Usage: pahcer-ui [options] [directory]

Open a directory (default: the current one) in the Pahcer UI app.
The directory may be anywhere inside a pahcer workspace.

Options:
  -C, --workspace <dir>  Directory to open
  -h, --help             Show this help

Environment:
  PAHCER_UI_APP  Path to Pahcer UI.app (or its executable). Defaults to
                 /Applications/Pahcer UI.app, or the Electron checkout this CLI was built in.
`;

class CliError extends Error {}

function parseArgs(args: string[]): { directory: string } | { help: true } {
  let directory: string | undefined;
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '-h' || arg === '--help' || arg === 'help') {
      return { help: true };
    }
    if (arg === '-C' || arg === '--workspace') {
      const value = args[++i];
      if (value === undefined) {
        throw new CliError(`${arg} requires a directory`);
      }
      directory = value;
    } else if (arg.startsWith('-')) {
      throw new CliError(`unknown option: ${arg}`);
    } else if (directory === undefined) {
      directory = arg;
    } else {
      throw new CliError(`unexpected argument: ${arg}`);
    }
  }
  return { directory: path.resolve(directory ?? '.') };
}

/** Command that starts (or hands over to) the resident Pahcer UI app. */
function appCommand(): { command: string; args: string[] } {
  const configured = process.env.PAHCER_UI_APP;
  const bundle = configured ?? '/Applications/Pahcer UI.app';
  if (existsSync(bundle)) {
    if (bundle.endsWith('.app')) {
      return { command: path.join(bundle, 'Contents', 'MacOS', 'Pahcer UI'), args: [] };
    }
    return { command: bundle, args: [] };
  }
  if (configured !== undefined) {
    throw new CliError(`PAHCER_UI_APP does not exist: ${configured}`);
  }

  // Development: the Electron in this checkout running the bundled main process.
  const mainEntry = path.join(__dirname, 'standalone', 'main.js');
  if (existsSync(mainEntry)) {
    // eslint-disable-next-line @typescript-eslint/no-require-imports
    const electron: unknown = require('electron');
    if (typeof electron === 'string') {
      return { command: electron, args: [mainEntry] };
    }
  }
  throw new CliError('Pahcer UI app not found. Install it to /Applications or set PAHCER_UI_APP.');
}

function main(): void {
  const parsed = parseArgs(process.argv.slice(2));
  if ('help' in parsed) {
    process.stdout.write(HELP);
    return;
  }
  if (!existsSync(parsed.directory) || !statSync(parsed.directory).isDirectory()) {
    throw new CliError(`not a directory: ${parsed.directory}`);
  }

  const { command, args } = appCommand();
  // The running app (single-instance) receives this argv and opens the window; a new app does so
  // itself. Detach so closing the terminal does not close the app.
  const child = spawn(command, [...args, parsed.directory], { detached: true, stdio: 'ignore' });
  child.once('error', (error) => {
    process.stderr.write(`pahcer-ui: failed to start ${command}: ${error.message}\n`);
    process.exitCode = 1;
  });
  child.unref();
}

try {
  main();
} catch (error) {
  if (error instanceof CliError) {
    process.stderr.write(`pahcer-ui: ${error.message}\n`);
    process.exitCode = 1;
  } else {
    throw error;
  }
}
