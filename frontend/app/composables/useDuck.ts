/** Bumped on every win or finished thing; DuckParty dances once per bump. */
export const duckParty = ref(0)
export const celebrate = () => { duckParty.value++ }

// ponytail: kept per device in localStorage (sound is a speakers-on-this-machine choice); move to /api/me if it should follow the user.
const SOUND_KEY = 'doti-celebration-sound'
export const celebrationSound = ref(import.meta.client ? localStorage.getItem(SOUND_KEY) !== 'off' : true)
if (import.meta.client) watch(celebrationSound, on => localStorage.setItem(SOUND_KEY, on ? 'on' : 'off'))
