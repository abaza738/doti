import type { Person } from '~/types'

/** The names of these people, for a line of text: "Sam Rivera, Priya Nair". */
export function usePeopleNames(ids: () => string[]) {
  const people = useData().list<Person>('people')
  return computed(() => ids().map(id => people.items.find(p => p.id === id)?.name).filter(Boolean).join(', '))
}
