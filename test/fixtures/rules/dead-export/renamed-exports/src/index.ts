import * as dialog from './dialog';
import * as motor from './motor';
import * as page from './page';

dialog.open();
motor.start();
page.default();
(await import('./loaded')).default();
void import('./later').then(({run}) => run());
