export type CategoryAppCapability = { id: string; acl?: boolean; time_usage?: boolean }
export type CategoryAppCapabilities = { apps: CategoryAppCapability[]; omitted?: number; invalid?: number }

export const categoryAppFlag = (value?: boolean) => value == null ? 'Not reported' : value ? 'True' : 'False'

export function matchingCategoryApps(view: CategoryAppCapabilities, query: string) {
  const search = query.trim().toLowerCase()
  return view.apps.filter(app => !search || app.id.toLowerCase().includes(search))
}
