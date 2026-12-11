import { CheckCircledIcon, CopyIcon } from "@radix-ui/react-icons";
import { memo, useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";
import { copyTextToClipboard } from "@/utils/clipboard";

type CopyToClipboardProps = {
  val: string | number | boolean;
  /** Accessible label, also used as the native tooltip. */
  label?: string;
  className?: string;
}

const CopyToClipboard = memo(function ({ val, label = "Copy", className }: CopyToClipboardProps){
  const [hasCopied, setHasCopied] = useState(false);
  const timer = useRef<number>();

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onClick = async () => {
    if (!(await copyTextToClipboard(val.toString()))) {
      return;
    }
    setHasCopied(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      setHasCopied(false);
    }, 2000);
  };

  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      onClick={onClick}
      className={cn(
        "mr-2 inline-flex shrink-0 cursor-pointer items-center border-0 bg-transparent p-0 text-muted-foreground hover:text-foreground",
        className
      )}
    >
      {
        hasCopied ?
        <CheckCircledIcon className="h-3 w-3 text-green-800 dark:text-green-500" />
        :
        <CopyIcon className="h-3 w-3" />
      }
    </button>
  );
});

export {
  CopyToClipboard
};