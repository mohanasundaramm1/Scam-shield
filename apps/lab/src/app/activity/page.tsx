"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Shell } from "@/components/shell";
import { Card, ScreenNote } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { localeOf, useMe } from "@/lib/hooks";

export default function Activity() {
  const me = useMe();
  const loc = localeOf(me.data);
  const feed = useQuery({ queryKey: ["activity"], enabled: !!me.data, queryFn: async () => unwrap(await api.GET("/v1/activity")).items });
  return (
    <Shell>
      <h1 className="text-3xl font-semibold">{loc === "es" ? "Actividad" : "Activity"}</h1>
      <ScreenNote what="Everything that happened to your sends, newest first." look="Holds, checks and outcomes, each with who did it." next="Open a send to see its status." />
      <Card>
        <ul className="grid gap-3">
          {feed.data?.map((i, n) => (
            <li key={n} className="flex flex-wrap items-baseline justify-between gap-2 border-b border-line pb-2 last:border-0">
              <span>{i.send_id ? <Link className="hover:text-accent" href={`/send/${i.send_id}`}>{i.text}</Link> : i.text}</span>
              <span className="text-sm text-muted">{i.actor} · {new Date(i.at).toLocaleString(loc)}</span>
            </li>
          ))}
        </ul>
      </Card>
    </Shell>
  );
}
