import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { resetAllStates, useAppDispatch, useAppSelector } from "@/redux/hooks";
import { Fragment, useEffect, useMemo, useRef, useState } from "react";

import { BRAND } from "@/branding.config";
import { CLUSTER_RAIL_WIDTH_PX } from "@/constants";
import { GitHubLogoIcon } from "@radix-ui/react-icons";
import { Link } from "@tanstack/react-router";
import { PlusIcon, SearchIcon, XIcon } from "lucide-react";
import { RootState } from "@/redux/store";
import { AccountButton, useIsAdmin } from "@/addons/extensions";
import { armArrivalCue } from "@/lib/sound";
import { cn } from "@/lib/utils";

const getClusterLabel = (name: string) => {
  const arn = name.match(/:cluster\/(.+)$/);
  if (arn) {
    return arn[1];
  }
  if (name.startsWith('gke_')) {
    return name.split('_').pop() || name;
  }
  const at = name.lastIndexOf('@');
  if (at > -1 && at < name.length - 1) {
    return name.slice(at + 1);
  }
  return name;
};

const getInitials = (name: string) => {
  const label = getClusterLabel(name);
  const parts = label.split(/[^a-zA-Z0-9]+/).filter(Boolean);

  if (parts.length > 1) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  // 'cluster1' -> C1 rather than CL, which would collide with 'cluster.local'.
  const trailingDigits = parts[0]?.match(/^([a-zA-Z]+)(\d+)/);
  if (trailingDigits) {
    return (trailingDigits[1][0] + trailingDigits[2][0]).toUpperCase();
  }
  return (parts[0] || label).slice(0, 2).toUpperCase();
};

type ClusterRailProps = {
  configName: string;
  clusterName: string;
  selectedResource: string;
};

const ClusterRail = ({ configName, clusterName, selectedResource }: ClusterRailProps) => {
  const dispatch = useAppDispatch();

  // Switching is defined once here. Clicking the cluster you're already on is
  // not a switch: it resets nothing and, just as importantly, arms nothing —
  // an armed cue with no load to consume it would sit there and go off on the
  // next unrelated list load (a sidebar resource-kind change, say).
  //
  // resetAllStates() puts every list slice back to `loading: true`, which is the
  // edge useArrivalCue waits for. armArrivalCue then decides whether this
  // selection deserves the cue at all: only a cluster that isn't connected yet
  // does, so hopping between clusters already in the rail stays silent.
  const selectCluster = (config: string, name: string, connected: boolean, isActive: boolean) => {
    if (isActive) return;
    dispatch(resetAllStates());
    armArrivalCue(config, name, connected);
  };
  const { clusters } = useAppSelector((state: RootState) => state.clusters);
  const canAddCluster = useIsAdmin();
  const [filter, setFilter] = useState('');

  const groups = Object.keys(clusters.kubeConfigs ?? {})
    .filter((config) => clusters.kubeConfigs[config].fileExists)
    .map((config) => ({
      config,
      label: clusters.kubeConfigs[config].name || config,
      clusters: Object.keys(clusters.kubeConfigs[config].clusters).map(
        (key) => clusters.kubeConfigs[config].clusters[key]
      ),
    }));

  const visibleGroups = useMemo(() => {
    const query = filter.trim().toLowerCase();
    if (!query) return groups;
    return groups
      .map((group) => ({
        ...group,
        clusters: group.clusters.filter(({ name }) => {
          const label = getClusterLabel(name).toLowerCase();
          return label.includes(query) || name.toLowerCase().includes(query);
        }),
      }))
      .filter((group) => group.clusters.length > 0);
  }, [groups, filter]);

  const visibleCount = visibleGroups.reduce((sum, group) => sum + group.clusters.length, 0);

  const activeKey = `${configName}::${clusterName}`;
  const tileRefs = useRef<Record<string, HTMLElement | null>>({});

  // Keep the current cluster visible when the rail is scrolled (e.g. after
  // switching clusters from the CMDK palette or landing on a deep link).
  useEffect(() => {
    const tile = tileRefs.current[activeKey];
    tile?.scrollIntoView({ block: 'nearest' });
  }, [activeKey, visibleCount]);

  return (
    <div
      className="relative flex shrink-0 flex-col items-center overflow-hidden border-r bg-muted/40 pt-1.5"
      style={{ width: CLUSTER_RAIL_WIDTH_PX }}
    >
      <TooltipProvider delayDuration={0}>
        <div className="relative w-full shrink-0 px-2 pb-1.5 pt-1">
          <SearchIcon className="pointer-events-none absolute left-4 top-1/2 size-3 -translate-y-[calc(50%+1px)] text-muted-foreground" />
          <input
            type="text"
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
            placeholder="Filter clusters..."
            aria-label="Filter clusters"
            className={cn(
              'h-7 w-full rounded-md border bg-background pl-7 pr-6 text-xs outline-none transition-colors',
              'placeholder:text-muted-foreground focus-visible:ring-1 focus-visible:ring-ring'
            )}
          />
          {filter && (
            <button
              type="button"
              onClick={() => setFilter('')}
              aria-label="Clear filter"
              className="absolute right-3.5 top-1/2 flex size-4 -translate-y-[calc(50%+1px)] items-center justify-center rounded-sm text-muted-foreground hover:text-foreground"
            >
              <XIcon className="size-3" />
            </button>
          )}
        </div>
        <div className="flex w-full min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto overflow-x-hidden px-2 py-0.5">
          {visibleCount === 0 && (
            <div className="px-1.5 py-2 text-xs text-muted-foreground">No clusters match</div>
          )}
          {visibleGroups.map((group, groupIndex) => (
            <Fragment key={group.config}>
              {groupIndex > 0 && <div className="my-1 h-px w-full shrink-0 bg-border" />}
              <div
                className="truncate px-1.5 pt-1 text-[11px] font-medium text-muted-foreground"
                title={group.label}
              >
                {group.label}
              </div>
              {group.clusters.map(({ name, connected }) => {
                const isActive = group.config === configName && name === clusterName;
                const key = `${group.config}::${name}`;

                return (
                  <Tooltip key={key}>
                    <TooltipTrigger asChild>
                      <Link
                        ref={(el) => {
                          tileRefs.current[key] = el;
                        }}
                        to={`/${group.config}/list?cluster=${name}&resourcekind=${selectedResource}`}
                        onClick={() => selectCluster(group.config, name, connected, isActive)}
                        aria-current={isActive ? 'page' : undefined}
                        className={cn(
                          'flex w-full items-center gap-2 rounded-md px-1.5 py-1 text-left outline-none transition-colors',
                          'focus-visible:ring-1 focus-visible:ring-ring',
                          isActive
                            ? 'bg-accent text-accent-foreground'
                            : 'text-foreground hover:bg-accent hover:text-accent-foreground'
                        )}
                      >
                        <span
                          className={cn(
                            'flex size-6 shrink-0 items-center justify-center rounded-md border text-[10px] font-medium',
                            isActive
                              ? 'border-transparent bg-foreground text-background'
                              : 'text-foreground'
                          )}
                          aria-hidden
                        >
                          {getInitials(name)}
                        </span>
                        <span className="min-w-0 flex-1 truncate text-xs font-medium">
                          {getClusterLabel(name)}
                        </span>
                        <span
                          className={cn(
                            'size-1.5 shrink-0 rounded-full',
                            connected ? 'bg-emerald-500' : 'bg-muted-foreground/60'
                          )}
                          aria-hidden
                        />
                      </Link>
                    </TooltipTrigger>
                    <TooltipContent side="right" className="max-w-xs">
                      <div className="font-medium">{getClusterLabel(name)}</div>
                      <div className="mt-0.5 flex items-center gap-1.5 opacity-70">
                        <span className="truncate">{group.label}</span>
                        {!connected && <span>· unreachable</span>}
                      </div>
                    </TooltipContent>
                  </Tooltip>
                );
              })}
            </Fragment>
          ))}

          {canAddCluster && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Link
                  to="/kwconfig"
                  className={cn(
                    'mt-1 flex w-full items-center gap-2 rounded-md border border-dashed border-border px-1.5 py-1 text-muted-foreground',
                    'outline-none transition-colors hover:border-foreground/30 hover:bg-accent hover:text-foreground',
                    'focus-visible:ring-1 focus-visible:ring-ring'
                  )}
                >
                  <span className="flex size-6 shrink-0 items-center justify-center">
                    <PlusIcon className="size-3.5" />
                  </span>
                  <span className="text-xs font-medium">Add cluster</span>
                </Link>
              </TooltipTrigger>
              <TooltipContent side="right">Add cluster</TooltipContent>
            </Tooltip>
          )}
        </div>

        <AccountButton placement="rail" />

        {BRAND.showGithubLink && (
          <div className="flex w-full shrink-0 justify-center border-t bg-muted/40 py-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  onClick={() => window.open('https://github.com/kubewall/kubewall', '_blank')}
                  className="flex size-6 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                >
                  <GitHubLogoIcon className="size-3.5" />
                  <span className="sr-only">kubewall on GitHub</span>
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">kubewall on GitHub</TooltipContent>
            </Tooltip>
          </div>
        )}
      </TooltipProvider>
    </div>
  );
};

export { ClusterRail };
