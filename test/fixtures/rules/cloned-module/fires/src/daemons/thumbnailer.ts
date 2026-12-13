import { type Child, fetchStatus, listProcesses, processAlive, readText, removeFile, sendSignal, sleep, spawnProcess, writeText } from './system';

const PID_FILE = '/var/run/thumbnailer.pid';
let child: Child | undefined;

// Ends every process a crashed run left behind.
export function killOrphans(): number {
  let killed = 0;
  for (const proc of listProcesses()) {
    if (proc.command.includes('thumbnailer') && proc.pid !== child?.pid) {
      sendSignal(proc.pid, 'SIGKILL');
      killed += 1;
    }
  }
  const stale = readText(PID_FILE);
  if (stale !== undefined && !processAlive(Number(stale))) {
    removeFile(PID_FILE);
  }
  return killed;
}

export function startService(args: string[]): Child {
  killOrphans();
  const started = spawnProcess('thumbnailer', ['--port', '7002', ...args]);
  writeText(PID_FILE, String(started.pid));
  child = started;
  console.log('thumbnailer started', started.pid);
  return started;
}

export async function waitReady(attempts: number): Promise<boolean> {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const status = await fetchStatus('http://127.0.0.1:7002/health');
    if (status === 200 || status === 204) {
      return true;
    }
    await sleep(500 * (attempt + 1));
  }
  console.log('thumbnailer did not get ready');
  return false;
}

export function stopService(): void {
  if (child === undefined) {
    return;
  }
  sendSignal(child.pid, 'SIGKILL');
  removeFile(PID_FILE);
  console.log('thumbnailer stopped', child.pid);
  child = undefined;
}

export function tailLog(lines: number): string[] {
  if (child === undefined) {
    return [];
  }
  const output = child.output.filter((line) => line.trim() !== '');
  return output.slice(Math.max(0, output.length - lines));
}

export function installService(home: string, version: string): string {
  const folder = home + '/services/thumbnailer/' + version;
  const marker = readText(folder + '/installed');
  if (marker === version) {
    console.log('thumbnailer is installed', version);
    return folder;
  }
  const unpack = spawnProcess('tar', ['-xzf', home + '/downloads/thumbnailer-' + version + '.tgz', '-C', folder]);
  if (!processAlive(unpack.pid) && unpack.output.length > 0) {
    throw new Error('thumbnailer did not unpack: ' + unpack.output.join('\n'));
  }
  writeText(folder + '/installed', version);
  writeText(folder + '/cache-version', '2');
  console.log('thumbnailer installed', version, folder);
  return folder;
}

export function statusLine(): string {
  if (child === undefined) {
    return 'thumbnailer: stopped';
  }
  const alive = processAlive(child.pid);
  const last = child.output.length > 0 ? child.output[child.output.length - 1] : '';
  return 'thumbnailer: ' + (alive ? 'running' : 'dead') + ' pid ' + child.pid + ' ' + last.slice(0, 80);
}
