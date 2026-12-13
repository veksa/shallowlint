import { type Child, fetchStatus, listProcesses, processAlive, readText, removeFile, sendSignal, sleep, spawnProcess, writeText } from './system';

const PID_FILE = '/var/run/indexer.pid';
let child: Child | undefined;

// Ends every process a crashed run left behind.
export function killOrphans(): number {
  let killed = 0;
  for (const proc of listProcesses()) {
    if (proc.command.includes('indexer') && proc.pid !== child?.pid) {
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
  const started = spawnProcess('indexer', ['--port', '7001', ...args]);
  writeText(PID_FILE, String(started.pid));
  child = started;
  console.log('indexer started', started.pid);
  return started;
}

export async function waitReady(attempts: number): Promise<boolean> {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const status = await fetchStatus('http://127.0.0.1:7001/health');
    if (status === 200) {
      return true;
    }
    await sleep(250 * (attempt + 1));
  }
  console.log('indexer did not get ready');
  return false;
}

export function stopService(): void {
  if (child === undefined) {
    return;
  }
  sendSignal(child.pid, 'SIGKILL');
  removeFile(PID_FILE);
  console.log('indexer stopped', child.pid);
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
  const folder = home + '/services/indexer/' + version;
  const marker = readText(folder + '/installed');
  if (marker === version) {
    console.log('indexer is installed', version);
    return folder;
  }
  const unpack = spawnProcess('tar', ['-xzf', home + '/downloads/indexer-' + version + '.tgz', '-C', folder]);
  if (!processAlive(unpack.pid) && unpack.output.length > 0) {
    throw new Error('indexer did not unpack: ' + unpack.output.join('\n'));
  }
  writeText(folder + '/installed', version);
  console.log('indexer installed', version, folder);
  return folder;
}

export function statusLine(): string {
  if (child === undefined) {
    return 'indexer: stopped';
  }
  const alive = processAlive(child.pid);
  const last = child.output.length > 0 ? child.output[child.output.length - 1] : '';
  return 'indexer: ' + (alive ? 'running' : 'dead') + ' pid ' + child.pid + ' ' + last.slice(0, 80);
}
