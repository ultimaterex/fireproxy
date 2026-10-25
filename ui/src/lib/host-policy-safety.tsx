import { createContext, useContext, useState, type Dispatch, type SetStateAction } from 'react'
export type HostPolicyLocks = Record<string, boolean>
type Safety = [HostPolicyLocks, Dispatch<SetStateAction<HostPolicyLocks>>]
export const HostPolicySafetyContext = createContext<Safety | null>(null)
export function useHostPolicySafety(): Safety {
  const shared = useContext(HostPolicySafetyContext)
  const local = useState<HostPolicyLocks>({})
  return shared ?? local
}
