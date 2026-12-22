export interface ShippedPackage {
  path: string
  name: string
  version: string
  licence: string
}
export function productionPackages(lock: { packages: Record<string, unknown> }): ShippedPackage[]
export function problems(packages: ShippedPackage[]): string[]
export function notices(lock: { packages: Record<string, unknown> }): string
