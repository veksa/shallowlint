const users = new Map<string, string>();
const teams = new Map<string, string>();

export function getUser(id: string): string | undefined {
  return users.get(id);
}

export function setUser(id: string): string | undefined {
  return users.get(id);
}

export function getTeam(id: string): string | undefined {
  return teams.get(id);
}

export function setTeam(id: string): string | undefined {
  return teams.get(id);
}

export function listUsers(id: string): string | undefined {
  return users.get(id);
}

export function listTeams(id: string): string | undefined {
  return teams.get(id);
}

export function removeUser(id: string): string | undefined {
  return users.get(id);
}

export function removeTeam(id: string): string | undefined {
  return teams.get(id);
}

export function resetAll(id: string): string | undefined {
  return teams.get(id);
}

export const fetchUser = (id: string) => getUser(id);
