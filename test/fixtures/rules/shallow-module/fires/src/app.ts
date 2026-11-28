import { fetchUser, getTeam, getUser, listTeams, listUsers, removeTeam, removeUser, resetAll, setTeam, setUser } from './store';

export function run(id: string): unknown[] {
  return [getUser(id), setUser(id), getTeam(id), setTeam(id), listUsers(id), listTeams(id), removeUser(id), removeTeam(id), resetAll(id), fetchUser(id)];
}
