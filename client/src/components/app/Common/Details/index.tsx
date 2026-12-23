import { Link, useNavigate } from "@tanstack/react-router";
import { PortForwardingDialog, ScaleDeployments } from "../../MiscDetailsContainer";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar";
import { Suspense, lazy, useEffect, useState } from "react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { createContainerData, createEventStreamQueryObject, getEventStreamUrl, resolveDetailsTab } from "@/utils";
import { resetYamlDetails, updateYamlDetails } from "@/data/Yaml/YamlSlice";
import { useDetailsWrapper, useFetchDataForDetails } from "../Hooks/Details";

import { CaretLeftIcon } from "@radix-ui/react-icons";
import { Events } from "../../Details/Events";
import FourOFourError from "../../Errors/404Error";
import { Loader } from "../../Loader";
import { Overview } from "../../Details/Overview";
import { DEPLOYMENT_ENDPOINT, PODS_ENDPOINT } from "@/constants";
import PageWithTerminal from "../../Layout/PageWithTerminal";
import { RootState } from "@/redux/store";
import { Row } from "@tanstack/react-table";
import { Separator } from "@/components/ui/separator";
import { Sparkles } from "lucide-react";
import { TableDelete } from "../../Table/TableDelete";
import { ThemeModeSelector } from "../ThemeModeSelector";
import { YamlEditor } from "../../Details/YamlEditor";
import addons from "@/addons";
import capabilities from "@/capabilities";
import { clearLogs } from "@/data/Workloads/Pods/PodLogsSlice";
import { kwDetails } from "@/routes";
import { useAppSelector } from "@/redux/hooks";
import { useDispatch } from "react-redux";
import { useEventSource } from "../Hooks/EventSource";
import { useSidebarSize } from "@/hooks/use-get-sidebar-size";
import { BRAND } from "@/branding.config";
import { PermissionGate, useDenied, useIsAdmin, withPermissionGate } from "@/addons/extensions";

// Resolved once at module load — null in free build, real component in premium.
const PodSSHTopBarButton = addons.terminal?.PodSSHTopBarButton ?? null;

const GatedSSHTopBarButton = PodSSHTopBarButton && withPermissionGate(PodSSHTopBarButton);
const GatedScaleDeployments = withPermissionGate(ScaleDeployments);
const GatedPortForwardingDialog = withPermissionGate(PortForwardingDialog);
const GatedTableDelete = withPermissionGate(TableDelete);

// Rollout history. The tab only exists when the capability is on AND the addon
// actually shipped a component: the capability alone isn't enough, because the
// stream it reads is served by a backend addon that is only compiled into
// premium builds — a tab that could only ever 404 is worse than no tab.
const RevisionsTab = addons.deploymentRevisions?.RevisionsTab ?? null;
const revisionsEnabled = !!capabilities.deploymentRevisions?.enabled && !!RevisionsTab;

// Per-resource topology focus view. `resourceTopologyKinds` is the precise
// set of `resourcekind` slugs the premium backend addon actually has a
// topology route for (see ResourceTopologyTab's addon type comment). It
// excludes Custom Resources and plain Endpoints (neither has a backend
// route) but, notably, does NOT exclude Custom Resource Definitions
// themselves, which do have one — check the set rather than guessing from
// the label.
const ResourceTopologyTab = addons.topology?.ResourceTopologyTab ?? null;
const topologyKinds = addons.topology?.resourceTopologyKinds ?? null;
const topologyTabEnabled = !!capabilities.topology?.enabled && !!ResourceTopologyTab && !!topologyKinds;

// kwAI pulls in every LLM provider SDK plus the markdown/highlight pipeline;
// load it only when the chat panel is actually opened.
const AiChat = lazy(() => import("../../kwAI").then((m) => ({ default: m.AiChat })));
// Imported directly from its own module (not the MiscDetailsContainer barrel)
// so xterm and its addons split into their own chunk, fetched only when the
// Logs tab is opened.
const PodLogs = lazy(() => import("../../MiscDetailsContainer/Logs").then((m) => ({ default: m.PodLogs })));

const KwDetails = () => {
  const dispatch = useDispatch();
  const navigate = useNavigate();
  const [showChat, setShowChat] = useState(false);
  const [fullScreen, setFullScreen] = useState(false);
  const { isMobile } = useSidebar();
  const leftSize = useSidebarSize("left-sidebar");
  const { config } = kwDetails.useParams();
  const { cluster, resourcekind, resourcename, group = '', kind = '', resource = '', version = '', namespace, tab } = kwDetails.useSearch();
  const { podDetails } = useAppSelector((state: RootState) => state.podDetails);
  const { serviceDetails } = useAppSelector((state: RootState) => state.serviceDetails);
  const { portForwardingList } = useAppSelector((state: RootState) => state.portForwardingList);
  const { loading, error, message } = useAppSelector((state: RootState) => state.portForwarding);
  const queryParamsObj: Record<string, string> = { config, cluster, namespace: namespace || '' };
  const resourceInitialData = useFetchDataForDetails({ cluster, config, group, kind, namespace, resource, resourcekind, resourcename, version });
  const resourceData = useDetailsWrapper({ loading: !!resourceInitialData?.loading, resourcekind });
  const isAdmin = useIsAdmin();
  const denied = useDenied(config, cluster, namespace || '');
  const deny = (verb: string, sub?: string) => denied(verb, { kind: resourcekind, group, resource, kindName: kind, sub });
  const logsDenied = deny('get', 'log');
  useEffect(() => {
    dispatch(resetYamlDetails());
    dispatch(clearLogs());
  }, [dispatch]);

  // Fetch yaml for kwAi
  const sendMessage = (message: Event[]) => {
    dispatch(updateYamlDetails(message));
  };

  useEventSource({
    url: getEventStreamUrl(
      `${resourcekind}${resourceInitialData?.label === 'Custom Resources' && namespace ? '/' + namespace : ''}`,
      createEventStreamQueryObject(
        config,
        cluster,
        namespace
      ),
      `/${resourcename}/yaml`,
      resourceInitialData?.label === 'Custom Resources' ? '&' + new URLSearchParams({ group, kind, resource, version }).toString() : ''
    ),
    sendMessage
  });

  if (!resourceInitialData) {
    return <FourOFourError />;
  }

  document.title = `${BRAND.appTitle} - ${resourceInitialData.label.toLowerCase()} - ${resourceData?.subHeading}`;

  const activeTab = resolveDetailsTab(tab, {
    hasLogs: resourceInitialData.label.toLowerCase() === PODS_ENDPOINT && !logsDenied,
    hasRevisions: revisionsEnabled && resourcekind === DEPLOYMENT_ENDPOINT,
    hasTopology: topologyTabEnabled && !!topologyKinds?.has(resourcekind),
  });

  const handleTabChange = (value: string) => {
    navigate({
      to: '/$config/details',
      params: { config },
      search: {
        cluster,
        resourcekind,
        resourcename,
        ...(group ? { group } : {}),
        ...(kind ? { kind } : {}),
        ...(resource ? { resource } : {}),
        ...(version ? { version } : {}),
        ...(namespace ? { namespace } : {}),
        ...(value === 'overview' ? {} : { tab: value }),
      },
      replace: true,
    });
  };

  const getListPageQueryparams = () => {
    const qp: Record<string, string> = {
      cluster: cluster,
      resourcekind: resourcekind
    };
    if (resourceInitialData.label === 'Custom Resources') {
      qp['group'] = group;
      qp['kind'] = kind;
      qp['resource'] = resource;
      qp['version'] = version;
    }
    return new URLSearchParams(qp).toString();
  };
  /* eslint-disable  @typescript-eslint/no-explicit-any */
  const selectedRows = [
    {
      original: {
        name: resourcename,
        namespace
      }
    }
  ] as Row<any>[];
  /* eslint-enable  @typescript-eslint/no-explicit-any */

  const redirectToListPage = () => {
    navigate({ to: `/${config}/list?${getListPageQueryparams()}` });
  };

  const onChatClose = () => {
    setShowChat(false);
    setFullScreen(false);
  };

  const getMaxWidth = () => {
    if (isMobile) {
      return 48;
    } else {
      return 47 + leftSize.width;
    }
  };

  return (
    <PageWithTerminal>
      <div className="h-full flex flex-col overflow-hidden">
      <div className="flex items-center gap-2 pl-2 pt-2 shrink-0">
        <span className="text-xs text-blue-600 dark:text-blue-500 hover:underline flex items-center">
          <Link to={`/${config}/list?${getListPageQueryparams()}`} className="flex items-center">
            <CaretLeftIcon className="h-3.5 w-3.5 mr-1" />
            {resourceInitialData.label}
          </Link>
        </span>
      </div>

      <div className="flex-1 min-h-0 flex flex-col space-y-2 pt-0 p-2 overflow-hidden" style={{ width: `calc(100vw - ${(getMaxWidth())}px)` }}>
        {
          resourceInitialData?.loading ? <Loader /> :
            <>
              <div className="flex items-center justify-between gap-1 mt-1">
                <SidebarTrigger />
                <Separator orientation="vertical" className="data-[orientation=vertical]:h-4 mr-2" />
                <h2 className="text-lg font-bold tracking-tight">
                  {resourceData?.subHeading}
                </h2>
                <div className="ml-auto">
                  {
                    resourcekind === 'deployments' &&
                    <GatedScaleDeployments deniedReason={deny('update', 'scale')} resourcename={resourcename} queryParams={new URLSearchParams(queryParamsObj).toString()} />
                  }
                  {
                    resourcekind === 'pods' &&
                    <>
                      {capabilities.terminal.enabled && GatedSSHTopBarButton && (
                        <GatedSSHTopBarButton
                          deniedReason={deny('create', 'exec')}
                          podName={podDetails.metadata.name}
                          namespace={podDetails.metadata.namespace}
                          configName={config}
                          clusterName={cluster}
                          containers={[
                            ...createContainerData(podDetails.spec, podDetails.status, "initContainers"),
                            ...createContainerData(podDetails.spec, podDetails.status, "containers"),
                          ].map(({ name, started, ready }) => ({ name, started: !!started, ready: !!ready }))}
                        />
                      )}
                      <GatedPortForwardingDialog
                        deniedReason={deny('create', 'portforward')}
                        resourcename={resourcename}
                        queryParams={new URLSearchParams(queryParamsObj).toString()}
                        config={config}
                        cluster={cluster}
                        resourceKind="pod"
                        details={podDetails}
                        portForwardingList={portForwardingList}
                        loading={loading}
                        error={error}
                        message={message}
                        getPortOptions={() =>
                          [...(podDetails.spec.initContainers || []), ...(podDetails.spec.containers || [])].map(container => {
                            const portObj = container.ports?.find(p => p.protocol?.toLowerCase() === 'tcp');
                            const optionLabel = `${container.name}${portObj ? `: ${portObj.containerPort}` : ""}`;
                            return {
                              value: optionLabel,
                              label: optionLabel,
                              containerName: container.name,
                            };
                          })
                        }
                        getPortValue={(selected, custom) =>
                          custom ? Number(custom) : Number(selected.split(": ")[1])
                        }
                        showCustomPortInput={true}
                      />
                    </>
                  }
                  {
                    resourcekind === 'services' &&
                    <GatedPortForwardingDialog
                        deniedReason={deny('create', 'portforward')}
                      resourcename={resourcename}
                      queryParams={new URLSearchParams(queryParamsObj).toString()}
                      config={config}
                      cluster={cluster}
                      resourceKind="service"
                      details={serviceDetails}
                      portForwardingList={portForwardingList}
                      loading={loading}
                      error={error}
                      message={message}
                      getPortOptions={() =>
                        serviceDetails.spec.ports?.filter(portObj => portObj?.protocol?.toLowerCase() === 'tcp').map(portObj => ({
                          value: `${portObj?.protocol}/${portObj?.port}`,
                          label: `${portObj?.protocol}/${portObj?.port}`,
                        })) || []
                      }
                      getPortValue={selected => Number(selected.split('/')[1])}
                    />
                  }
                  <GatedTableDelete deniedReason={deny('delete')} selectedRows={selectedRows} postDeleteCallback={redirectToListPage} />
                  <ThemeModeSelector />
                  {isAdmin &&
                    <TooltipProvider>
                      <Tooltip delayDuration={0}>
                        <TooltipTrigger asChild>
                          <div className="ml-2 relative inline-block cursor-pointer" onClick={() => setShowChat(!showChat)}>
                            <div className="absolute inset-0 bg-gradient-to-r from-pink-500 via-purple-600 to-blue-500 rounded-sm blur-[3px] animate-pulse"></div>
                            <div className="relative inline-flex i gap-[0.125rem] w-12 h-8 bg-background rounded-md flex items-center justify-center border border-gray-200 dark:border-none shadow-sm  hover:bg-accent hover:text-accent-foreground">
                              <Sparkles className="w-4 h-4" />
                              <span className='text-xs'>AI</span>
                            </div>
                          </div>
                        </TooltipTrigger>
                        <TooltipContent side="bottom">
                          kwAI Chat
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  }
                </div>

              </div>
              {/* No resourceData means the details stream has not delivered a
                  usable payload yet (see useFetchDataForDetails). Render the
                  loader rather than nothing: this branch used to collapse to an
                  empty page, which made a pending stream indistinguishable from
                  a broken one. */}
              {!resourceData ? <Loader /> :
                /* `key` forces a fresh Tabs instance per resource. Radix keeps the
                   selected tab in internal state, and `defaultValue` only applies on
                   mount - but a details -> details navigation changes nothing but the
                   search params, so this component never remounts on its own. Without
                   the key the previous resource's tab stays selected, and any tab that
                   doesn't exist for the new resource (Revisions, which is deployments
                   only; Logs, which is pods only) leaves NO panel matching the active
                   value: the tab strip renders, the body is empty, and the Overview
                   panel - the only thing that mounts miscComponent, and so the only
                   thing that opens the workload's pods stream - never renders at all. */
                <Tabs key={`${resourcekind}/${resourcename}`} value={activeTab} onValueChange={handleTabChange} className="flex flex-col flex-1 min-h-0">
                  <TabsList className="grid w-full grid-cols-6 md:grid-cols-6 sm:grid-cols-4 mb-2 shrink-0">
                    <TabsTrigger value='overview' autoFocus={true}>Overview</TabsTrigger>
                    <TabsTrigger value='yaml'>YAML</TabsTrigger>
                    <TabsTrigger value='events'>Events</TabsTrigger>
                    {resourceInitialData.label.toLowerCase() === PODS_ENDPOINT && (
                      <PermissionGate deniedReason={logsDenied} className="w-full [&_fieldset]:w-full">
                        <TabsTrigger value='logs' className="w-full" disabled={!!logsDenied}>Logs</TabsTrigger>
                      </PermissionGate>
                    )}
                    {revisionsEnabled && resourcekind === DEPLOYMENT_ENDPOINT && <TabsTrigger value='revisions'>Revisions</TabsTrigger>}
                    {topologyTabEnabled && topologyKinds?.has(resourcekind) && <TabsTrigger value='topology'>Topology</TabsTrigger>}
                  </TabsList>

                  <ResizablePanelGroup
                    direction="horizontal"
                    className="flex-1 min-h-0"
                    style={{ overflow: 'hidden' }}
                  >
                    {
                      !fullScreen &&
                      <ResizablePanel className="border-t-0 mr-2 min-w-80" style={{ overflow: 'hidden' }} id="details" order={1} defaultSize={showChat ? 55 : 100}>
                        <TabsContent className="mt-0 h-full overflow-auto overscroll-contain" value='overview'>
                          <Overview
                            details={[resourceData.detailCard]}
                            lableConditions={resourceData.lableConditionsCardDetails}
                            annotations={resourceData.annotationCardDetails}
                            miscComponent={resourceData.miscComponent}
                          />
                        </TabsContent>
                        <TabsContent className="mt-0 h-full overflow-auto overscroll-contain" value='yaml'>
                          <YamlEditor
                            name={resourcename}
                            configName={config}
                            clusterName={cluster}
                            instanceType={`${resourcekind}${resourceInitialData.label === 'Custom Resources' && namespace ? '/' + namespace : ''}`}
                            namespace={namespace || ''}
                            extraQuery={resourceInitialData.label === 'Custom Resources' ? '&' + new URLSearchParams({ group, kind, resource, version }).toString() : ''}
                            readOnlyReason={deny('patch')}
                          />
                        </TabsContent>
                        <TabsContent className="mt-0 h-full overflow-auto overscroll-contain" value='events'>
                          <Events
                            name={resourcename}
                            configName={config}
                            clusterName={cluster}
                            instanceType={resourcekind}
                            namespace={namespace || ''}
                          />
                        </TabsContent>
                        {
                          revisionsEnabled && resourcekind === DEPLOYMENT_ENDPOINT && RevisionsTab &&
                          <TabsContent className="mt-0 h-full overflow-auto overscroll-contain" value='revisions'>
                            <RevisionsTab
                              deploymentName={resourcename}
                              namespace={namespace || ''}
                              configName={config}
                              clusterName={cluster}
                            />
                          </TabsContent>
                        }
                        {
                          resourceInitialData.label.toLowerCase() === PODS_ENDPOINT &&
                          <TabsContent className="mt-0 h-full overflow-hidden" value='logs'>
                            <Suspense fallback={<Loader />}>
                              <PodLogs
                                name={podDetails?.metadata?.name}
                                configName={config}
                                clusterName={cluster}
                                namespace={podDetails?.metadata?.namespace}
                              />
                            </Suspense>
                          </TabsContent>

                        }
                        {
                          topologyTabEnabled && ResourceTopologyTab && topologyKinds?.has(resourcekind) &&
                          <TabsContent className="mt-0 h-full overflow-hidden" value='topology'>
                            <ResourceTopologyTab
                              resourceKind={resourcekind}
                              resourceName={resourcename}
                              namespace={namespace || ''}
                              configName={config}
                              clusterName={cluster}
                            />
                          </TabsContent>
                        }
                      </ResizablePanel>
                    }
                    {
                      showChat &&
                      <>
                        {!fullScreen && <ResizableHandle withHandle className="mt-2 w-0" />}
                        <ResizablePanel className="border-t border-r border-l rounded-lg" id="ai-chat" order={2} minSize={30} defaultSize={fullScreen ? 100 : 45}>
                          <Suspense fallback={<Loader />}>
                            <AiChat isDetailsPage={true} customHeight="chatbot-details-height" onClose={onChatClose} isFullscreen={fullScreen} onToggleFullscreen={() => setFullScreen(!fullScreen)} />
                          </Suspense>
                        </ResizablePanel>
                      </>
                    }
                  </ResizablePanelGroup>
                </Tabs>

              }

            </>
        }
      </div>
      </div>
    </PageWithTerminal>
  );
};

export {
  KwDetails
};
