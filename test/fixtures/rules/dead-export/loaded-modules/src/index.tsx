import {createRouter, lazy, mount, prefetch, register, start, type Screen} from './host';
import {help} from './help';
import {Route} from 'untyped-router';

const Home = lazy(() => import('./pages/home'));
const loadSettings = () => import('./pages/settings');
const Settings = lazy(loadSettings);
const Profile = lazy(async () => {
    const page = await import('./pages/profile');
    return page;
});
const About = lazy(async () => import('./pages/about'));
const routes = [{path: '/cart', component: () => import('./pages/cart')}];
createRouter({routes});

const screens: Record<string, () => Promise<Screen>> = {inbox: () => import('./screens/inbox')};
register(await import('./plugins/audit'));
void import('./plugins/metrics').then(register);
mount(() => import('./plugins/panel'));
(await Promise.all([import('./plugins/limits'), import('./plugins/quota')])).forEach(register);

start({job: () => import('./jobs/mail')});
prefetch(() => import('./pages/cold'));
await import('./telemetry');
const {open} = await import('./dialog');
open();
(await help).show();

export const app = [Home, Settings, Profile, About, screens, <Route lazy={() => import('./jobs/route')} />];
