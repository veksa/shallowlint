const users = new Map<string, string>();
const teams = new Map<string, string>();

function step0(value: number): number {
  return value + 0;
}

function step1(value: number): number {
  return value + 1;
}

function step2(value: number): number {
  return value + 2;
}

function step3(value: number): number {
  return value + 3;
}

function step4(value: number): number {
  return value + 4;
}

function step5(value: number): number {
  return value + 5;
}

function step6(value: number): number {
  return value + 6;
}

function step7(value: number): number {
  return value + 7;
}

function step8(value: number): number {
  return value + 8;
}

function step9(value: number): number {
  return value + 9;
}

export function getUser(id: string): string | undefined {
  return users.get(id + step0(0));
}

export function setUser(id: string): string | undefined {
  return users.get(id + step1(1));
}

export function getTeam(id: string): string | undefined {
  return teams.get(id + step2(2));
}

export function setTeam(id: string): string | undefined {
  return teams.get(id + step3(3));
}

export function listUsers(id: string): string | undefined {
  return users.get(id + step4(4));
}

export function listTeams(id: string): string | undefined {
  return teams.get(id + step5(5));
}

export function removeUser(id: string): string | undefined {
  return users.get(id + step6(6));
}

export function removeTeam(id: string): string | undefined {
  return teams.get(id + step7(7));
}

export function resetAll(id: string): string | undefined {
  return teams.get(id + step8(8));
}

