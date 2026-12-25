import './index.css';

import { NAVIGATION_ROUTE as ALL_NAVIGATION_ROUTES, CUSTOM_RESOURCES_ENDPOINT } from "@/constants";
import { ChevronRight, DatabaseIcon, LayersIcon, LayoutDashboard, LayoutGridIcon, NetworkIcon, ShieldHalf, SlidersHorizontalIcon, UngroupIcon, Workflow } from "lucide-react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { SidebarContent, SidebarGroup, SidebarGroupLabel, Sidebar as SidebarMainComponent, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarMenuSub, SidebarMenuSubButton, SidebarMenuSubItem, SidebarRail, useSidebar } from "@/components/ui/sidebar";
import { createEventStreamQueryObject, getEventStreamUrl } from "@/utils";
import { memo, useEffect, useMemo, useState } from "react";
import { useAppDispatch, useAppSelector } from "@/redux/hooks";
import { useNavigate, useRouter, useRouterState } from "@tanstack/react-router";

import { CustomResources } from "@/types";
import { SidebarNavigator } from "./Navigator";
import { SvgRenderer } from '../Common/SvgRenderer';
import { cn } from "@/lib/utils";
import { stripBasePath } from "@/lib/basePath";
import { fetchClusters } from "@/data/KwClusters/ClustersSlice";
import kwLogoDark from '../../../assets/kw-dark-theme.svg';
import kwLogoDarkIcon from '../../../assets/kubewall-logo-light.svg';
import kwLogoLight from '../../../assets/kw-light-theme.svg';
import kwLogoLightIcon from '../../../assets/kubewall-logo-dark.svg';
import { resetCustomResourcesList } from "@/data/CustomResources/CustomResourcesListSlice";
import { updateCustomResources } from "@/data/CustomResources/CustomResourcesSlice";
import { useEventSource } from "../Common/Hooks/EventSource";
import { useTheme } from "@/components/app/ThemeProvider";
import { BRAND } from "@/branding.config";
import { useVisibleNavigation } from "@/addons/extensions";
import addons from "@/addons";
import capabilities from "@/capabilities";

interface SidebarProps extends React.HTMLAttributes<HTMLDivElement> {
}

// Resolved once at module load, same pattern as every other addon slot (see
// Common/Details/index.tsx) — free builds have no enterprise-client
// submodule, so this is null and the nav entry below never renders.
const topologyNavEnabled = !!capabilities.topology?.enabled && !!addons.topology?.TopologyView;
const dashboardNavEnabled = !!capabilities.dashboard?.enabled && !!addons.dashboard?.DashboardView;


const Sidebar = memo(function ({ className }: SidebarProps) {
  const [activeTab, setActiveTab] = useState('');
  // Narrow selector (shallow-compared by useStore) so this component only
  // re-renders when pathname/search actually change, not on every router
  // state transition (pending, matches, hover-preload, ...).
  const { pathname, search } = useRouterState({
    select: (state) => ({ pathname: state.location.pathname, search: state.location.search }),
  });
  const navigate = useNavigate();
  const routerForce = useRouter();
  const dispatch = useAppDispatch();
  const { isDark } = useTheme();
  const configName = stripBasePath(pathname).split('/')[1];
  const queryParams = new URLSearchParams(search);
  const clusterName = queryParams.get('cluster') || '';
  const {
    clusters
  } = useAppSelector((state) => state.clusters);
  const {
    customResourcesNavigation
  } = useAppSelector((state) => state.customResources);
  const { open, isMobile, openMobile } = useSidebar();
  const { navigation: NAVIGATION_ROUTE, isCustomResourceVisible } = useVisibleNavigation(configName, clusterName);
  const [openMenus, setOpenMenus] = useState<Record<string, boolean>>({});

  const sortedCustomResources = useMemo(() => {
    const result: typeof customResourcesNavigation = {};

    for (const group of Object.keys(customResourcesNavigation)) {
      const { resources, ...rest } = customResourcesNavigation[group];
      const visible = resources.filter(({ route }) => isCustomResourceVisible(route));
      if (visible.length === 0) {
        continue;
      }

      result[group] = {
        ...rest,
        resources: visible.sort((a, b) => a.name.localeCompare(b.name)),
      };
    }

    return result;
  }, [customResourcesNavigation, isCustomResourceVisible]);

  useEffect(() => {
    const currentRoute = new URL(location.href).searchParams.get('resourcekind') || '';
    if (currentRoute.toLowerCase() === 'customresources') {
      const route = queryParams.get('group');
      if (route) {
        setOpenMenus({
          [route]: true
        });
      }
    }
    else if (currentRoute.toLowerCase() !== 'customresourcedefinitions') {
      Object.keys(ALL_NAVIGATION_ROUTES).forEach((category) => {
        if (ALL_NAVIGATION_ROUTES[category].some(({ route }) => route === currentRoute)) {
          setOpenMenus(() => ({
            [category]: true,
          }));
          return;
        }
      });
    }
  // Opens the menu of the current route once, on mount.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);


  const toggleMenu = (route: string) => {
    setOpenMenus((prev) => ({
      ...prev,
      [route]: !prev[route],
    }));
  };

  const onNavClick = (routeValue: string) => {
    setActiveTab(routeValue);
    navigate({ to: `/${configName}/list?cluster=${encodeURIComponent(clusterName)}&resourcekind=${routeValue}` });
    routerForce.invalidate();
  };

  const onDashboardNavClick = () => {
    setActiveTab('dashboard');
    navigate({ to: `/${configName}/dashboard?cluster=${encodeURIComponent(clusterName)}` });
    routerForce.invalidate();
  };

  const onTopologyNavClick = () => {
    setActiveTab('topology');
    navigate({ to: `/${configName}/topology?cluster=${encodeURIComponent(clusterName)}` });
    routerForce.invalidate();
  };

  const onCustomResourcesNavClick = (route: string, name: string) => {
    const routeKeys = new URLSearchParams(route);
    setActiveTab((routeKeys.get('kind') || '').toLowerCase());
    if (activeTab.toLowerCase() !== name.toLowerCase()) {
      dispatch(resetCustomResourcesList());
    }

    navigate({ to: `/${configName}/list?cluster=${encodeURIComponent(clusterName)}&resourcekind=customresources&${route}` });
  };

  useEffect(() => {
    if (!clusters.kubeConfigs) {
      dispatch(fetchClusters());
    }
  }, [clusters, dispatch]);


  const sendMessage = (message: CustomResources[]) => {
    dispatch(updateCustomResources(message));
  };

  useEventSource({
    url: getEventStreamUrl(
      CUSTOM_RESOURCES_ENDPOINT,
      createEventStreamQueryObject(
        configName,
        clusterName
      )),
    sendMessage
  });

  const getResourceIcon = (resourceType: string) => {
    switch (resourceType) {
      case 'cluster':
        return <LayoutGridIcon width={16} />;
      case 'workloads':
        return <UngroupIcon width={16} />;
      case 'configuration':
        return <SlidersHorizontalIcon width={16} />;
      case 'accesscontrol':
        return <ShieldHalf width={16} />;
      case 'network':
        return <NetworkIcon width={16} />;
      case 'storage':
        return <DatabaseIcon width={16} />;
      default:
        return <LayersIcon width={16} />;
    }
  };

  const getActiveNav = (route: string, check = false) => {
    return route === (!check ? queryParams.get('kind') : queryParams.get('resourcekind'));
  };

  const resourceKind = queryParams.get('resourcekind') || '';

  // A group is highlighted when the open page is one of its children.
  const isGroupActive = (group: string) =>
    NAVIGATION_ROUTE[group].some(({ route }) => route === resourceKind);

  const isCustomResourceGroupActive = (group: string) =>
    resourceKind.toLowerCase() === 'customresources' && queryParams.get('group') === group;

  return (
    <div id="left-sidebar" className={cn("col-span-1", className)}>
      <div className="h-screen space-y-4 py-1">
        {
          <>
            <SidebarMainComponent collapsible="icon">
              <SidebarContent>
                <SidebarGroup>
                  <SidebarMenu>
                    <SidebarMenuItem className="cursor-pointer">
                      <SidebarMenuButton asChild>
                        <div className={`flex items-center ${open || openMobile ? "justify-start pl-4" : "justify-center"}`}>
                          <a onClick={() => onNavClick('pods')}>
                            <img
                              className={`${open || openMobile ? "w-28" : "w-4 max-w-none"}`}
                              src={isDark ? (open || openMobile ? kwLogoDark : kwLogoDarkIcon) : (open || openMobile ? kwLogoLight : kwLogoLightIcon)}
                              alt={BRAND.appName}
                            />
                          </a>
                        </div>
                      </SidebarMenuButton>
                      <SidebarNavigator setOpenMenus={setOpenMenus} />
                    </SidebarMenuItem>
                    {
                      dashboardNavEnabled && (
                        <SidebarMenuItem className="cursor-pointer">
                          <SidebarMenuButton
                            asChild
                            className="group-data-[collapsible=icon]:justify-center"
                            isActive={pathname.endsWith('/dashboard')}
                            tooltip="Dashboard"
                          >
                            <a onClick={onDashboardNavClick}>
                              <LayoutDashboard size={16} />
                              <span className="truncate group-data-[collapsible=icon]:hidden">Dashboard</span>
                            </a>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      )
                    }
                    {
                      topologyNavEnabled && (
                        <SidebarMenuItem className="cursor-pointer">
                          <SidebarMenuButton
                            asChild
                            className="group-data-[collapsible=icon]:justify-center"
                            isActive={pathname.endsWith('/topology')}
                            tooltip="Topology"
                          >
                            <a onClick={onTopologyNavClick}>
                              <Workflow size={16} />
                              <span className="truncate group-data-[collapsible=icon]:hidden">Topology</span>
                            </a>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      )
                    }
                    {
                      Object.keys(NAVIGATION_ROUTE).map((route) => (
                        <Collapsible
                          key={route}
                          asChild
                          open={openMenus[route]}
                          className="group/collapsible"
                        >
                          <SidebarMenuItem>
                            <DropdownMenu key={`${route}-${open}`}>
                              <CollapsibleTrigger asChild onClick={(e) => { toggleMenu(route); e.stopPropagation(); }}>
                                <DropdownMenuTrigger asChild>
                                  <SidebarMenuButton className='group-data-[collapsible=icon]:justify-center' isActive={isGroupActive(route)} tooltip={route}>
                                    {getResourceIcon(route.toLowerCase().split(' ').join(''))}
                                    <span className='truncate group-data-[collapsible=icon]:hidden'>{route}</span>
                                    <ChevronRight size={16} className="ml-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 group-data-[collapsible=icon]:hidden" />
                                  </SidebarMenuButton>
                                </DropdownMenuTrigger>
                              </CollapsibleTrigger>
                              <CollapsibleContent>
                                <SidebarMenuSub>
                                  {
                                    NAVIGATION_ROUTE[route].map(({ name, route: routeValue }) => {
                                      return (
                                        <SidebarMenuSubItem key={routeValue} className="cursor-pointer">
                                          <SidebarMenuSubButton asChild isActive={getActiveNav(routeValue, true)}>
                                            <a onClick={() => onNavClick(routeValue)} title={name}>
                                              <span>{name}</span>
                                            </a>
                                          </SidebarMenuSubButton>
                                        </SidebarMenuSubItem>
                                      );
                                    })
                                  }

                                </SidebarMenuSub>
                              </CollapsibleContent>

                              {
                                !open && <DropdownMenuContent
                                  className=" min-w-56 rounded-lg"
                                  align="start"
                                  side={isMobile ? "bottom" : "right"}
                                  onCloseAutoFocus={(event) => event.preventDefault()}
                                >
                                  <DropdownMenuLabel className="truncate font-medium text-gray-800 dark:text-gray-200">{route}</DropdownMenuLabel>
                                  <DropdownMenuSeparator />
                                  <DropdownMenuGroup className='overflow-auto max-h-64'>
                                    {
                                      NAVIGATION_ROUTE[route].map(({ name, route: routeValue }) => {
                                        return (
                                          <DropdownMenuItem
                                            key={routeValue}
                                            onClick={() => onNavClick(routeValue)}
                                            className="gap-2 cursor-pointer text-gray-600 dark:text-gray-300"
                                          >
                                            {name}
                                          </DropdownMenuItem>
                                        );
                                      })
                                    }
                                  </DropdownMenuGroup>
                                </DropdownMenuContent>
                              }

                            </DropdownMenu>

                          </SidebarMenuItem>
                        </Collapsible>
                      ))
                    }
                  </SidebarMenu>
                </SidebarGroup>

                <SidebarGroup>
                  <SidebarGroupLabel className="group-data-[collapsible=icon]:hidden truncate">Custom Resources</SidebarGroupLabel>
                  <SidebarMenu>
                    <SidebarMenuItem className="cursor-pointer">
                      <SidebarMenuButton className='group-data-[collapsible=icon]:justify-center' asChild isActive={resourceKind === 'customresourcedefinitions'} tooltip='Definitions'>
                        <a onClick={() => onNavClick('customresourcedefinitions')}>
                          {getResourceIcon('customesources')}
                          <span className='truncate group-data-[collapsible=icon]:hidden'>Definitions</span>
                        </a>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                    {Object.keys(sortedCustomResources).map((customResourceGroup) => (
                      <Collapsible
                        key={customResourceGroup}
                        asChild
                        open={openMenus[customResourceGroup]}
                        className="group/collapsible"
                      >
                        <SidebarMenuItem>
                          <DropdownMenu key={`${customResourceGroup}-${open}`}>
                            <CollapsibleTrigger asChild onClick={() => toggleMenu(customResourceGroup)}>
                              <DropdownMenuTrigger asChild>
                                <SidebarMenuButton className='group-data-[collapsible=icon]:justify-center' isActive={isCustomResourceGroupActive(customResourceGroup)} tooltip={customResourceGroup}>

                                  <div className="flex size-4 shrink-0 items-center justify-center">
                                    <SvgRenderer
                                      name={customResourcesNavigation[customResourceGroup].resources[0].icon}
                                      className="size-4 object-contain"
                                      minWidth={16}
                                    />
                                  </div>
                                  <span className='truncate group-data-[collapsible=icon]:hidden'>{customResourceGroup}</span>
                                  <ChevronRight size={16} className="ml-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 group-data-[collapsible=icon]:hidden" />
                                </SidebarMenuButton>
                              </DropdownMenuTrigger>
                            </CollapsibleTrigger>

                            <CollapsibleContent>
                              <SidebarMenuSub>
                                {sortedCustomResources[customResourceGroup].resources.map((customResource) => (
                                  <SidebarMenuSubItem key={customResource.name} className="cursor-pointer">
                                    <SidebarMenuSubButton asChild isActive={getActiveNav(customResource.name)}>
                                      <a onClick={() => onCustomResourcesNavClick(customResource.route, customResource.name)} title={customResource.name}>
                                        <span className="group-data-[collapsible=icon]:hidden">{customResource.name}</span>
                                      </a>
                                    </SidebarMenuSubButton>
                                  </SidebarMenuSubItem>
                                ))
                                }


                              </SidebarMenuSub>
                            </CollapsibleContent>
                            {
                              !open && <DropdownMenuContent
                                className=" min-w-56 rounded-lg"
                                align="start"
                                side={isMobile ? "bottom" : "right"}
                                onCloseAutoFocus={(event) => event.preventDefault()}
                              >
                                <DropdownMenuLabel className="truncate font-medium text-gray-800 dark:text-gray-200">{customResourceGroup}</DropdownMenuLabel>
                                <DropdownMenuSeparator />
                                <DropdownMenuGroup className='overflow-auto max-h-64'>
                                  {
                                    sortedCustomResources[customResourceGroup].resources
                                      .map((customResource) => (
                                        <DropdownMenuItem
                                          key={customResource.name}
                                          onClick={() => onCustomResourcesNavClick(customResource.route, customResource.name)}
                                          className="gap-2 p-2 cursor-pointer text-gray-600 dark:text-gray-300"
                                        >
                                          {customResource.name}
                                        </DropdownMenuItem>
                                      )
                                      )
                                  }
                                </DropdownMenuGroup>
                              </DropdownMenuContent>
                            }

                          </DropdownMenu>
                        </SidebarMenuItem>
                      </Collapsible>
                    ))
                    }
                  </SidebarMenu>
                </SidebarGroup>
              </SidebarContent>
              <SidebarRail />
            </SidebarMainComponent>
          </>
        }

      </div>
    </div>
  );
});
export {
  Sidebar
};