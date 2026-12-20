import * as Tsnet from '@wuguishifu/expo-tsnet';
import { registerRootComponent } from 'expo';

import { App } from './App';

// Starting here rather than in a component connects as early as possible, and only once.
Tsnet.start({
  hostname: 'expo-tsnet-example',
  controlUrl: process.env.EXPO_PUBLIC_CONTROL_URL,
}).catch((error) => console.error(error));

registerRootComponent(App);
