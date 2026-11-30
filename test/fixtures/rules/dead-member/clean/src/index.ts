import { attach } from './log/sink';
import { ConsoleSink, LineBuffer, Point } from './log/console';
import { SmtpSender, type Sender } from './mail/sender';
import { PrintTask } from './mail/task';

const sender: Sender = new SmtpSender();
sender.send('ops');
new PrintTask().start();
attach(new ConsoleSink());
console.log(JSON.stringify(new Point(1, 2)));
const raw: any = new LineBuffer();
raw.flush();
