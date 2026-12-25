type CatalogItem = {
  name: string; id: string; pack_id: string; version: string;
  aliases?: string[]; tasks?: string[]; description?: string;
};

export function matchesLibraryQuery(item: CatalogItem, query: string) {
  const parts = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (!parts.length) return true;
  const fields = [item.name, item.id, item.pack_id, item.version, item.description,
    ...(item.aliases ?? []), ...(item.tasks ?? [])].join(' ').toLowerCase();
  return parts.every(part => fields.includes(part));
}

// Keep the first matching resource selected when a filter removes the previous selection.
export function selectedResource<T extends {id: string}>(visible: T[], selectedId: string) {
  return visible.find(item => item.id === selectedId) ?? visible[0] ?? null;
}
