// Dark / light / follow-the-system theme. The choice is kept per device.

const KEY = 'sh.theme';
const light = matchMedia('(prefers-color-scheme: light)');

export const theme = $state({
  mode: localStorage.getItem(KEY) || 'dark', // dark | light | auto
  dark: true,
});

function apply() {
  theme.dark = theme.mode === 'auto' ? !light.matches : theme.mode !== 'light';
  document.documentElement.dataset.theme = theme.dark ? 'dark' : 'light';
}

export function setTheme(mode) {
  theme.mode = mode;
  localStorage.setItem(KEY, mode);
  apply();
}

export function nextTheme() {
  setTheme({ dark: 'light', light: 'auto', auto: 'dark' }[theme.mode] || 'dark');
}

light.addEventListener('change', apply);
apply();

// chart series: the light theme needs deeper colours to stay readable on white
const DARK = ['#a98bff', '#4cc3e8', '#f0c38a', '#4cc38a', '#ff8a97', '#e5a13a', '#8fd3ff', '#d68cff'];
const LIGHT = ['#7b4cf5', '#0e8fb5', '#c27a12', '#1f9d63', '#d9455a', '#a8650c', '#2f7fc4', '#a03fd6'];
export const seriesColors = () => (theme.dark ? DARK : LIGHT);

export const chartTheme = () => theme.dark
  ? { axis: '#8a8299', grid: '#1f1b29' }
  : { axis: '#6f6884', grid: '#e8e3f0' };
