import { type Child, fetchStatus, listProcesses, processAlive, readText, removeFile, sendSignal, sleep, spawnProcess, writeText } from './system';

const PID_FILE = '/var/run/mailer.pid';
let child: Child | undefined;

// Ends every process a crashed run left behind.
export function killOrphans(): number {
  let killed = 0;
  for (const proc of listProcesses()) {
    if (proc.command.includes('mailer') && proc.pid !== child?.pid) {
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
  const started = spawnProcess('mailer', ['--port', '7003', ...args]);
  writeText(PID_FILE, String(started.pid));
  child = started;
  console.log('mailer started', started.pid);
  return started;
}

export async function waitReady(attempts: number): Promise<boolean> {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const status = await fetchStatus('http://127.0.0.1:7003/health');
    if (status === 200) {
      return true;
    }
    await sleep(250 * (attempt + 1));
  }
  console.log('mailer did not get ready');
  return false;
}

export async function stopService(): Promise<void> {
  if (child === undefined) {
    return;
  }
  // Lets the mailer finish what it is sending before it is killed.
  sendSignal(child.pid, 'SIGTERM');
  await sleep(1000);
  if (processAlive(child.pid)) {
    sendSignal(child.pid, 'SIGKILL');
  }
  removeFile(PID_FILE);
  console.log('mailer stopped', child.pid);
  child = undefined;
}

export function tailLog(lines: number): string[] {
  if (child === undefined || lines <= 0) {
    return [];
  }
  const output = child.output.filter((line) => line.trim() !== '');
  return output.slice(Math.max(0, output.length - lines));
}

export function installService(home: string, version: string): string {
  const folder = home + '/services/mailer/' + version;
  const marker = readText(folder + '/installed');
  if (marker === version) {
    return folder;
  }
  const unpack = spawnProcess('tar', ['-xzf', home + '/downloads/mailer-' + version + '.tgz', '-C', folder]);
  if (!processAlive(unpack.pid) && unpack.output.length > 0) {
    throw new Error('mailer did not unpack: ' + unpack.output.join('\n'));
  }
  writeText(folder + '/installed', version);
  console.log('mailer installed', version, folder);
  return folder;
}

export function statusLine(): string {
  if (child === undefined) {
    return 'mailer: stopped';
  }
  const alive = processAlive(child.pid);
  const last = child.output.length > 0 ? child.output[child.output.length - 1] : '';
  return 'mailer: ' + (alive ? 'running' : 'dead') + ' pid ' + child.pid + ' ' + last.slice(0, 120);
}
