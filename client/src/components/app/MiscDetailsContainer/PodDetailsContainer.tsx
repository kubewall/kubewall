import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { createContainerData, createEventStreamQueryObject, defaultOrValue, getEventStreamUrl } from "@/utils";
import { useAppDispatch, useAppSelector } from "@/redux/hooks";

import { Badge } from "@/components/ui/badge";
import { CopyToClipboard } from "@/components/app/Common/CopyToClipboard";
import { CubeIcon } from "@radix-ui/react-icons";
import { PORT_FORWARDING_ENDPOINT } from "@/constants";
import { PortForwardingListResponse } from "@/types";
import { RelativeTime } from "@/components/app/Common/RelativeTime";
import addons from "@/addons";
import { useDenied, withPermissionGate } from "@/addons/extensions";
import { memo } from "react";
import { updatePortForwardingList } from "@/data/Workloads/Pods/PortForwardingListSlice";
import { useEventSource } from "../Common/Hooks/EventSource";
import { useRouterState } from "@tanstack/react-router";
import { stripBasePath } from "@/lib/basePath";

// Resolved once at module load — null in free build, real component in premium.
const PodSSHButton = addons.terminal?.PodSSHButton ?? null;
const GatedSSHButton = PodSSHButton && withPermissionGate(PodSSHButton);

const PodDetailsContainer = memo(function () {
  // Narrow selector (shallow-compared) so this component only re-renders
  // when pathname/search actually change, not on every router state transition.
  const { pathname, search } = useRouterState({
    select: (state) => ({ pathname: state.location.pathname, search: state.location.search }),
  });
  const configName = stripBasePath(pathname).split('/')[1];
  const queryParams = new URLSearchParams(search);
  const clusterName = queryParams.get('cluster') || '';
  const dispatch = useAppDispatch();
  const {
    podDetails,
  } = useAppSelector((state) => state.podDetails);
  const containerCards = createContainerData(podDetails.spec, podDetails.status, "containers");
  const initContainerCards = createContainerData(podDetails.spec, podDetails.status, "initContainers");
  const execDenied = useDenied(configName, clusterName, podDetails?.metadata?.namespace || '')('create', { kind: 'pods', sub: 'exec' });
  const sendMessage = (message: PortForwardingListResponse[]) => {
    dispatch(updatePortForwardingList(message));
  };

  useEventSource({
    url: getEventStreamUrl(
      PORT_FORWARDING_ENDPOINT,
      createEventStreamQueryObject(
        configName,
        clusterName
      )),
    sendMessage
  });

  return (
    <>
      {
        initContainerCards.length > 0 &&
        <div className="mt-2">
          <Card className="shadow-none rounded-lg">
            <CardHeader className="p-4 ">
              <CardTitle className="text-sm font-medium">InitContainers <span className="text-xs">({initContainerCards.length})</span></CardTitle>
            </CardHeader>
            <CardContent className="px-4">
              <div className="items-start justify-center gap-6 rounded-lg grid-cols-1 lg:grid-cols-2 sm:grid">
                {
                  initContainerCards.map(({ image, command, imageId, containerId, imagePullPolicy, lastRestart, name, ready, restartReason, restarts, started, terminationMessagePolicy }) => {
                    return (
                      <div key={name} className="grid items-start">
                        <Card className="shadow-none rounded-lg border-dashed">
                          <CardHeader className="p-5">
                            <CardTitle className="flex items-center justify-between">
                              <div className="flex flex-1 items-center">
                                <CubeIcon className="mr-2 h-3.5 w-3.5" />
                                <div className="text-sm font-normal break-all mr-1 shrink min-w-0">{name}</div>
                                {GatedSSHButton && (
                                  <GatedSSHButton
                                    deniedReason={execDenied}
                                    podName={podDetails.metadata.name}
                                    namespace={podDetails.metadata.namespace}
                                    containerName={name}
                                    configName={configName}
                                    clusterName={clusterName}
                                    started={!!started}
                                    ready={!!ready}
                                  />
                                )}
                              </div>
                              <div>
                                {
                                  started ? <Badge variant="default">Started</Badge> : <Badge variant="destructive">Not Started</Badge>
                                }
                                {
                                  ready ? <Badge className="ml-1" variant="secondary">Ready</Badge> : <Badge className="ml-1" variant="destructive">Not Ready</Badge>
                                }
                              </div>
                            </CardTitle>
                          </CardHeader>
                          <CardContent className="boder p-0">
                            <div className="py-1.5 border-t border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(image)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(image)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image ID</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(imageId)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(imageId)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Container ID</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(containerId)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(containerId)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Command</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(command)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(command)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image Pull Policy</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(imagePullPolicy)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(imagePullPolicy)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Restarts</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(restarts)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(restarts)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Restart Reason</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(restartReason)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(restartReason)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Last Restart</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  <RelativeTime timestamp={lastRestart} />
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(lastRestart)} />
                                </div>
                              </div>
                            </div>
                            <div className="py-1.5 flex flex-row">
                              <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Termination Message Policy</div>
                              <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                                <div className="break-all basis-[97%] ">
                                  {defaultOrValue(terminationMessagePolicy)}
                                </div>
                                <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                  <CopyToClipboard val={defaultOrValue(terminationMessagePolicy)} />
                                </div>
                              </div>
                            </div>
                          </CardContent>
                        </Card>
                      </div>
                    );
                  })
                }
              </div>
            </CardContent>
          </Card>
        </div>
      }

      <div className="mt-2">
        <Card className="shadow-none rounded-lg">
          <CardHeader className="p-4 ">
            <CardTitle className="text-sm font-medium">Containers <span className="text-xs">({containerCards.length})</span></CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <div className="items-start justify-center gap-6 rounded-lg grid-cols-1 lg:grid-cols-2 sm:grid">
              {
                containerCards.map(({ image, command, imageId, containerId, imagePullPolicy, lastRestart, name, ready, restartReason, restarts, started, terminationMessagePolicy }) => {
                  return (
                    <div key={name} className="grid items-start">
                      <Card className="shadow-none rounded-lg border-dashed">
                        <CardHeader className="p-5">
                          <CardTitle className="flex items-center justify-between">
                            <div className="flex flex-1 items-center">
                              <CubeIcon className="mr-2 h-3.5 w-3.5" />
                              <div className="text-sm font-normal break-all mr-1 shrink min-w-0">{name}</div>
                              {GatedSSHButton && (
                                <GatedSSHButton
                                  deniedReason={execDenied}
                                  podName={podDetails.metadata.name}
                                  namespace={podDetails.metadata.namespace}
                                  containerName={name}
                                  configName={configName}
                                  clusterName={clusterName}
                                  started={!!started}
                                  ready={!!ready}
                                />
                              )}
                            </div>
                            <div>
                              {
                                started ? <Badge variant="default">Started</Badge> : <Badge variant="destructive">Not Started</Badge>
                              }
                              {
                                ready ? <Badge className="ml-1" variant="secondary">Ready</Badge> : <Badge className="ml-1" variant="destructive">Not Ready</Badge>
                              }
                            </div>
                          </CardTitle>
                        </CardHeader>
                        <CardContent className="boder p-0">
                          <div className="py-1.5 border-t border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(image)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(image)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image ID</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(imageId)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(imageId)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Container ID</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(containerId)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(containerId)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Command</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(command)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(command)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Image Pull Policy</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(imagePullPolicy)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(imagePullPolicy)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Restarts</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(restarts)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(restarts)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Restart Reason</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(restartReason)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(restartReason)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5  border-b last:border-b-0 border-dashed flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Last Restart</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                <RelativeTime timestamp={lastRestart} />
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(lastRestart)} />
                              </div>
                            </div>
                          </div>
                          <div className="py-1.5 flex flex-row">
                            <div className="pl-4 text-sm font-medium text-muted-foreground basis-1/3">Termination Message Policy</div>
                            <div className="flex flex-row text-sm font-normal basis-2/3 group/item">
                              <div className="break-all basis-[97%] ">
                                {defaultOrValue(terminationMessagePolicy)}
                              </div>
                              <div className="basis-[3%] group/edit invisible group-hover/item:visible flex items-center">
                                <CopyToClipboard val={defaultOrValue(terminationMessagePolicy)} />
                              </div>
                            </div>
                          </div>
                        </CardContent>
                      </Card>
                    </div>
                  );
                })
              }
            </div>
          </CardContent>
        </Card>
      </div>
    </>
  );
});

export {
  PodDetailsContainer
};