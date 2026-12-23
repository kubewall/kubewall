export type DetailsTab = 'overview' | 'yaml' | 'events' | 'logs' | 'revisions' | 'topology';

type AvailableDetailsTabs = {
  hasLogs: boolean;
  hasRevisions: boolean;
  hasTopology: boolean;
};

// A tab carried in a shared URL is only honoured when this resource, build and
// user actually have that tab. Unknown or unavailable values fall back to
// Overview rather than leaving the tab strip without a matching panel.
export const resolveDetailsTab = (requestedTab: string | undefined, available: AvailableDetailsTabs): DetailsTab => {
  if (requestedTab === 'yaml' || requestedTab === 'events') return requestedTab;
  if (requestedTab === 'logs' && available.hasLogs) return 'logs';
  if (requestedTab === 'revisions' && available.hasRevisions) return 'revisions';
  if (requestedTab === 'topology' && available.hasTopology) return 'topology';
  return 'overview';
};
