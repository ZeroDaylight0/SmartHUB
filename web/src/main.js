import { mount } from 'svelte';
import '@fontsource-variable/onest';
import '@fontsource-variable/jetbrains-mono';
import './app.css';
import './lib/theme.svelte.js'; // sets the theme before the first paint
import App from './App.svelte';

const start = () => mount(App, { target: document.getElementById('app') });

// `npm run demo` builds a static page that runs on sample data, without the backend.
if (import.meta.env.VITE_DEMO) import('./demo/mock.js').then((m) => { m.installDemo(); start(); });
else start();
