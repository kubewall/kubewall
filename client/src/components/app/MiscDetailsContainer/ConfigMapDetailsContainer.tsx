import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

import { CodeBlock } from "../Common/CodeBlock";
import { CopyToClipboard } from "../Common/CopyToClipboard";
import { memo } from "react";
import { useAppSelector } from "@/redux/hooks";

const ConfigMapDetailsContainer = memo(function () {
  const {
    configMapDetails,
  } = useAppSelector((state) => state.configMapDetails);

  const { data } = configMapDetails;

  return (
    <div className="mt-2">
      <Card className="shadow-none rounded-lg">
        <CardHeader className="p-4 ">
          <CardTitle className="text-sm font-medium flex items-center shadow-none">
            Data
          </CardTitle>
        </CardHeader>
        <CardContent className="px-4">
          <div className="items-start gap-6 rounded-lg grid">
            <Card className="shadow-none rounded-lg border-dashed overflow-x-auto">
              <CardContent className="boder p-0 ">
                {
                  data && Object.keys(data).map((key: string) => {
                    // Multi-line values render as a tall code block, where the key
                    // belongs beside the first line rather than the middle.
                    const singleLine = !(data[key] || '').replace(/\n$/, '').includes('\n');

                    return (
                      <div key={key} className={`py-1.5 border-b last:border-b-0 border-dashed flex flex-row group/item ${singleLine ? 'items-center' : 'items-start'}`}>
                        <div className="pl-4 text-sm basis-1/4 flex items-center gap-2">
                          <span className="break-all">{key}</span>
                          <CopyToClipboard
                            val={key}
                            label={`Copy key ${key}`}
                            className="invisible group-hover/item:visible"
                          />
                        </div>
                        <div className="flex flex-row text-sm font-normal basis-3/4">
                          <div className="min-w-0 flex-1 break-all ">
                            <CodeBlock value={data[key] || ''} fileName={key} />
                          </div>
                          {/* Tall (multi-line) values: pin the copy button to the
                              first line instead of centring it on the whole block. */}
                          <div className={`shrink-0 invisible group-hover/item:visible flex justify-end pl-2 ${singleLine ? 'items-center' : 'items-start pt-1.5'}`}>
                            <CopyToClipboard
                              val={data[key] || ''}
                              label={`Copy value of ${key}`}
                            />
                          </div>
                        </div>
                      </div>
                    );
                  })
                }
              </CardContent>
            </Card>
          </div>
        </CardContent>
      </Card>
    </div>
  );
});

export {
  ConfigMapDetailsContainer
};