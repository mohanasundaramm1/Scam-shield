"use client";
import { Shell } from "@/components/shell";
import { SendForm } from "@/components/send-form";
import { localeOf, useMe } from "@/lib/hooks";

export default function SendPage() {
  const me = useMe();
  const loc = localeOf(me.data);
  return (
    <Shell>
      {me.data && (
        <div className="mx-auto max-w-xl">
          <SendForm me={me.data} loc={loc} />
        </div>
      )}
    </Shell>
  );
}
