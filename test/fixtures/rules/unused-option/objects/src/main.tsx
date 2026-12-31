import { createElement } from 'react';
import { Badge, Field, Row } from './badge';
import Card from './card';
import { connect, open, Pool, readLimits, setLimits } from './files';
import { Chip, Clock, Menu, MenuItem, Tile, Trigger } from './loose';
import { first, last } from './range';

const given = { text: 'tea', tone: 'warm' } as const;
const settings = { host: 'localhost', port: 80 };

console.log(
  <Card title="Tea">
    <Badge text="new" />
    <Field label="Name" />
    <Row left="a" />
  </Card>,
  <Card title="Coffee" note="hot" />,
  <Chip {...given} />,
  createElement(Tile, { name: 'a' }),
  <Menu asChild>
    <Trigger />
  </Menu>,
  <Menu>
    <MenuItem name="a" />
  </Menu>,
  <Clock />,
  open('a.txt'),
  open('b.txt', { flag: 'w' }),
  new Pool({ size: 4 }),
  connect(settings),
  setLimits({ low: 1 }),
  readLimits().high,
  first({ list: [1, 2], from: 1 }),
  last({ list: [1, 2] }),
);
