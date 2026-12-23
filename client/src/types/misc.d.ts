import { CustomResourcesPrinterColumns } from "./CustomResources";

type HeaderList = {
  title: string;
  // eslint-disable-next-line  @typescript-eslint/no-explicit-any
  accessorFn?: (property: any) => void
  accessorKey?: string;
  enableSorting?: boolean;
  enableGlobalFilter?: boolean;
}

type ResourceDetailsSearch = {
  namespace: string;
};

type kwListSearch = {
  cluster: string;
  resourcekind: string;
  group?: string;
  kind?: string;
  resource?: string;
  version?: string;
};

type kwDetailsSearch = {
  cluster: string;
  resourcename: string;
  resourcekind: string;
  group?: string;
  kind?: string;
  resource?: string;
  version?: string;
  namespace?: string;
  tab?: string;
};

type kwTopologySearch = {
  cluster: string;
};

type kwDashboardSearch = {
  cluster: string;
  namespace?: string;
};

type CustomResoucesListSearch = {
  group: string;
  version: string;
  resource: string;
  kind: string;
};

type NavigationRoutes = {
  [key: string]: {
    route: string,
    name: string
  }[];
};

type ClusterDetails = {
  configName: string;
  clusterName: string;
};

type TableColumns = {
  count: number;
  configName: string;
  clusterName: string;
  instanceType: string;
  loading: boolean;
  queryParams?: string;
};

type CustomResources = {
  activeVersion: string;
  age: string,
  hasUpdated: boolean,
  name: string,
  scope: string,
  queryParam: string,
  spec: {
    conversion: {
      strategy: string
    },
    group: string,
    icon: string,
    names: {
      kind: string,
      listKind: string,
      plural: string,
      shortNames: string | null,
      singular: string
    },
    scope: string
  },
  versions: number,
  additionalPrinterColumns: CustomResourcesPrinterColumns[];
};

type CustomResourcesNavigationKeys = {
  resources: {
    icon: string;
    name: string;
    route: string;
    scope: string;
    additionalPrinterColumns: CustomResourcesPrinterColumns[];
  }[];
};

type CustomResourcesNavigation = {
  [key: string]: CustomResourcesNavigationKeys;
};

type KeyValue = {
  [key: string]: string
};

type KeyValueNull = ({
  [key: string]: string | number | null
} | null);

type OwnerReference = {
  apiVersion?: string | null;
  kind: string;
  name: string;
  controller?: boolean | null;
};

type DetailsCardLink = {
  resourcekind: string;
  resourcename: string;
  namespace?: string;
  customResource?: {
    group: string;
    kind: string;
  };
};

type DetailsCards = {
  label: string;
  value: string | number | true;
  link?: DetailsCardLink;
}[];

type BadgeDetails = {
  fieldLabel: string;
  data: {
    [k: string]: string | number | null;
  } | null | undefined;
  defaultLabelCount: number;
}[];

type CommonSearchParams = {
  config: string;
} & kwListSearch & kwDetailsSearch;

type Combobox = {
  setValue: (value: string) => void;
  value: string;
  placeholder: string;
  data: {
    label: string;
    value: string;
    icon?: React.ComponentType<{ className?: string }>;
  }[];
};

export {
  ClusterDetails,
  Combobox,
  CustomResources,
  CustomResoucesListSearch,
  CustomResourcesNavigationKeys,
  CustomResourcesNavigation,
  HeaderList,
  ResourceDetailsSearch,
  NavigationRoutes,
  TableColumns,
  kwListSearch,
  kwDetailsSearch,
  kwTopologySearch,
  kwDashboardSearch,
  KeyValue,
  KeyValueNull,
  OwnerReference,
  DetailsCardLink,
  DetailsCards,
  BadgeDetails,
  CommonSearchParams
};
