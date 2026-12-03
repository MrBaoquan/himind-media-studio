import type {AssetPack} from '../types';

export type AssetPackReference = Pick<AssetPack, 'id' | 'version'>;

export type AssetPackContract = {
  schema: 'himind.asset-pack.v1';
  pack_id: string;
  version: string;
};

export function assetPackReferenceKey(pack: AssetPackReference): string {
  return `${pack.id}@${pack.version}`;
}

export function findAssetPack(referenceKey: string, packs: AssetPack[]): AssetPack | null {
  if (!referenceKey) return null;
  return packs.find((pack) => assetPackReferenceKey(pack) === referenceKey) ?? null;
}

export function toAssetPackContract(pack: AssetPackReference | null): AssetPackContract | undefined {
  if (!pack) return undefined;
  return {schema: 'himind.asset-pack.v1', pack_id: pack.id, version: pack.version};
}
