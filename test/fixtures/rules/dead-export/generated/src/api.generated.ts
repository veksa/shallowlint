import { Client, request } from './http';
import './trace';

const client = new Client();

export const loadUser = (id: string) => request('/users/' + id, client.token());
