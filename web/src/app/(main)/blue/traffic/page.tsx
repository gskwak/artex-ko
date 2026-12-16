"use client";

import * as React from "react";

import Link from "next/link";

import { ChevronLeftIcon, ChevronRightIcon, DownloadIcon, FilterXIcon, RadioTowerIcon, RefreshCwIcon, SearchIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useActiveLocale } from "@/i18n/locale-store";
import { type BlueEvent, type BluePcapOverview, blueApi } from "@/lib/blue-api";
import { blueAssetsApi } from "@/lib/blue-assets-api";
import { useBlueTrafficCopy } from "@/lib/blue-traffic-copy";
import { trafficFields } from "@/lib/blue-traffic-fields";
import { cn } from "@/lib/utils";

import { BlueSeverityBadge, blueDate } from "../_components/blue-ui";

const PAGE_SIZES = [25, 50, 100, 200];
const PROTOCOLS = ["TCP", "UDP", "ICMP", "HTTP", "DNS", "TLS"];

function fmtBytes(size: number) {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

export default function BlueTrafficPage() {
  const copy = useBlueTrafficCopy();
  const locale = useActiveLocale();
  const [tab, setTab] = React.useState<"logs" | "packets">("logs");
  const [page, setPage] = React.useState(0);
  const [size, setSize] = React.useState(50);
  const [search, setSearch] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [source, setSource] = React.useState("");
  const [sourceQuery, setSourceQuery] = React.useState("");
  const [protocol, setProtocol] = React.useState("all");
  const [reload, setReload] = React.useState(0);
  const [logs, setLogs] = React.useState<BlueEvent[]>([]);
  const [packets, setPackets] = React.useState<BluePcapOverview[]>([]);
  const [total, setTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [selectedLog, setSelectedLog] = React.useState<BlueEvent | null>(null);
  const [selectedPacket, setSelectedPacket] = React.useState<BluePcapOverview | null>(null);

  React.useEffect(() => {
    const timer = window.setTimeout(() => {
      setQuery(search.trim());
      setSourceQuery(source.trim());
    }, 300);
    return () => window.clearTimeout(timer);
  }, [search, source]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: these filters intentionally reset the page.
  React.useEffect(() => setPage(0), [tab, size, query, sourceQuery, protocol]);
  // Keep the newest page fresh without moving someone browsing older records.
  React.useEffect(() => {
    if (page !== 0) return;
    const timer = window.setInterval(() => setReload((value) => value + 1), 5000);
    return () => window.clearInterval(timer);
  }, [page]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload explicitly triggers a fresh request.
  React.useEffect(() => {
    let active = true;
    setLoading(true);
    setError("");
    const request =
      tab === "logs"
        ? blueApi.traffic({
            limit: size,
            offset: page * size,
            q: query,
            source: sourceQuery,
            protocol: protocol === "all" ? "" : protocol,
          })
        : blueApi.pcaps({ limit: size, offset: page * size, q: query });
    request
      .then((result) => {
        if (!active) return;
        if (page > 0 && result.total <= page * size) {
          setPage(Math.max(0, Math.ceil(result.total / size) - 1));
          return;
        }
        if (tab === "logs") setLogs((result as { items: BlueEvent[] }).items);
        else setPackets((result as { items: BluePcapOverview[] }).items);
        setTotal(result.total);
      })
      .catch((cause: unknown) => {
        if (active)
          setError(cause instanceof Error ? cause.message : tab === "logs" ? copy.loadFailed : copy.packetLoadFailed);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [copy.loadFailed, copy.packetLoadFailed, page, protocol, query, reload, size, sourceQuery, tab]);

  const rows = tab === "logs" ? logs : packets;
  const pages = Math.max(1, Math.ceil(total / size));
  const first = total === 0 ? 0 : page * size + 1;
  const last = Math.min(total, page * size + rows.length);
  const selectedFields = selectedLog ? trafficFields(selectedLog) : null;
  const download = (id: number) =>
    void blueAssetsApi
      .downloadPcap(id)
      .catch((cause: unknown) => toast.error(cause instanceof Error ? cause.message : copy.packetLoadFailed));

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{copy.title}</h1>
          <p className="text-sm text-muted-foreground">{copy.subtitle}</p>
        </div>
        <div className="flex items-center gap-4 text-sm">
          <span className="inline-flex items-center gap-1.5 rounded-md border border-emerald-500/20 bg-emerald-500/15 px-2 py-0.5 text-xs font-medium text-emerald-600 dark:text-emerald-400">
            <RadioTowerIcon className="size-3.5" />
            {tab === "logs" ? copy.networkLogs : copy.packetCaptures}
          </span>
          <span className="text-xs text-muted-foreground">
            {copy.pagination} <span className="tabular-nums">{total}</span>
          </span>
        </div>
      </div>
      <Tabs value={tab} onValueChange={(value) => setTab(value as "logs" | "packets")}>
        <TabsList>
          <TabsTrigger value="logs">{copy.networkLogs}</TabsTrigger>
          <TabsTrigger value="packets">{copy.packetCaptures}</TabsTrigger>
        </TabsList>
        <TabsContent value={tab} className="mt-3 space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" className="h-8" onClick={() => setReload((value) => value + 1)} disabled={loading}>
              <RefreshCwIcon className={cn("size-3.5", loading && "animate-spin")} />
              {copy.refresh}
            </Button>
            <div className="relative max-w-sm flex-1">
              <SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                aria-label={copy.search}
                placeholder={copy.search}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                className="h-8 pl-8"
              />
            </div>
            <Select value={String(size)} onValueChange={(value) => setSize(Number(value))}>
              <SelectTrigger size="sm" className="w-28" aria-label={copy.pageSize}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {PAGE_SIZES.map((value) => (
                  <SelectItem key={value} value={String(value)}>
                    {value}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
              <span className="tabular-nums">
                {first}–{last} / {total}
              </span>
              <Button
                variant="outline"
                size="icon"
                className="size-8"
                disabled={page === 0 || loading}
                onClick={() => setPage((value) => value - 1)}
                aria-label={copy.previous}
              >
                <ChevronLeftIcon />
              </Button>
              <span className="tabular-nums">
                {page + 1} / {pages}
              </span>
              <Button
                variant="outline"
                size="icon"
                className="size-8"
                disabled={page + 1 >= pages || loading}
                onClick={() => setPage((value) => value + 1)}
                aria-label={copy.next}
              >
                <ChevronRightIcon />
              </Button>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 rounded-md border bg-muted/30 px-2 py-1.5">
            {tab === "logs" ? (
              <>
                <span className="pl-1 text-xs font-medium text-muted-foreground">{copy.source}</span>
                <Input
                  aria-label={copy.sourceSearch}
                  placeholder={copy.sourceSearch}
                  value={source}
                  onChange={(event) => setSource(event.target.value)}
                  className="h-8 w-44"
                />
                <Select value={protocol} onValueChange={setProtocol}>
                  <SelectTrigger size="sm" className="w-32" aria-label={copy.protocol}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">{copy.allProtocols}</SelectItem>
                    {PROTOCOLS.map((value) => (
                      <SelectItem key={value} value={value}>
                        {value}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {(source || protocol !== "all") && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-8"
                    onClick={() => {
                      setSource("");
                      setProtocol("all");
                    }}
                  >
                    <FilterXIcon className="size-3.5" />
                    {copy.clearFilters}
                  </Button>
                )}
              </>
            ) : null}
            <span className="text-xs text-muted-foreground">
              {tab === "logs" ? copy.trafficHint : copy.packetHint}
            </span>
            {tab === "logs" && (
              <Button asChild variant="link" size="sm" className="h-auto p-0">
                <Link href="/blue/events">{copy.importEvents}</Link>
              </Button>
            )}
          </div>
          <Card className="flex h-[calc(100vh-15rem)] min-h-0 flex-col overflow-hidden py-0">
            <div className="min-h-0 flex-1 overflow-auto">
              <Table className={tab === "logs" ? "min-w-[980px]" : "min-w-[780px]"}>
                <TableHeader className="sticky top-0 z-10 bg-card">
                  {tab === "logs" ? (
                    <TableRow>
                      <TableHead className="w-40">{copy.time}</TableHead>
                      <TableHead className="w-32">{copy.source}</TableHead>
                      <TableHead>{copy.origin}</TableHead>
                      <TableHead>{copy.destination}</TableHead>
                      <TableHead className="w-28">{copy.protocol}</TableHead>
                      <TableHead>{copy.eventType}</TableHead>
                      <TableHead className="w-24">{copy.severity}</TableHead>
                      <TableHead className="w-20">{copy.case}</TableHead>
                    </TableRow>
                  ) : (
                    <TableRow>
                      <TableHead className="w-40">{copy.captureTime}</TableHead>
                      <TableHead>{copy.asset}</TableHead>
                      <TableHead>{copy.interval}</TableHead>
                      <TableHead className="w-24 text-right">{copy.size}</TableHead>
                      <TableHead className="w-20">{copy.case}</TableHead>
                      <TableHead className="w-20" />
                    </TableRow>
                  )}
                </TableHeader>
                <TableBody>
                  {tab === "logs" &&
                    logs.map((item) => {
                      const fields = trafficFields(item);
                      return (
                        <TableRow
                          key={item.id}
                          className={cn("cursor-pointer", selectedLog?.id === item.id && "bg-accent")}
                          onClick={() => setSelectedLog(item)}
                        >
                          <TableCell className="whitespace-nowrap text-xs tabular-nums">
                            {blueDate(item.occurred_at, locale)}
                          </TableCell>
                          <TableCell className="max-w-32 truncate text-xs" title={item.source}>
                            {item.source}
                          </TableCell>
                          <TableCell className="max-w-40 truncate font-mono text-xs" title={fields.sourceEndpoint}>
                            {fields.sourceEndpoint || "—"}
                          </TableCell>
                          <TableCell className="max-w-40 truncate font-mono text-xs" title={fields.destinationEndpoint}>
                            {fields.destinationEndpoint || "—"}
                          </TableCell>
                          <TableCell className="font-mono text-xs">{fields.protocol || "—"}</TableCell>
                          <TableCell className="max-w-52">
                            <div className="truncate" title={item.event_type}>
                              {item.event_type}
                            </div>
                            <div
                              className="truncate text-xs text-muted-foreground"
                              title={fields.url || fields.host || item.message}
                            >
                              {fields.url || fields.host || item.message}
                            </div>
                          </TableCell>
                          <TableCell>
                            <BlueSeverityBadge severity={item.severity} locale={locale} />
                          </TableCell>
                          <TableCell>
                            {item.case_id ? (
                              <Link
                                href={`/blue/cases/detail?id=${item.case_id}`}
                                onClick={(event) => event.stopPropagation()}
                                className="hover:underline"
                              >
                                #{item.case_id}
                              </Link>
                            ) : (
                              "—"
                            )}
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  {tab === "packets" &&
                    packets.map((item) => (
                      <TableRow
                        key={item.id}
                        className={cn("cursor-pointer", selectedPacket?.id === item.id && "bg-accent")}
                        onClick={() => setSelectedPacket(item)}
                      >
                        <TableCell className="whitespace-nowrap text-xs tabular-nums">
                          {blueDate(item.created_at, locale)}
                        </TableCell>
                        <TableCell>
                          <span className="font-medium">{item.asset_label}</span>
                          <span className="ml-1 font-mono text-xs text-muted-foreground">#{item.asset_id}</span>
                        </TableCell>
                        <TableCell className="whitespace-nowrap text-xs">
                          {blueDate(item.start_at, locale)} – {blueDate(item.end_at, locale)}
                        </TableCell>
                        <TableCell className="text-right font-mono text-xs">{fmtBytes(item.size)}</TableCell>
                        <TableCell>
                          {item.case_id ? (
                            <Link
                              href={`/blue/cases/detail?id=${item.case_id}`}
                              onClick={(event) => event.stopPropagation()}
                              className="hover:underline"
                            >
                              #{item.case_id}
                            </Link>
                          ) : (
                            "—"
                          )}
                        </TableCell>
                        <TableCell>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={copy.download}
                            onClick={(event) => {
                              event.stopPropagation();
                              download(item.id);
                            }}
                          >
                            <DownloadIcon className="size-4" />
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))}
                  {loading && rows.length === 0 && (
                    <TableRow>
                      <TableCell
                        colSpan={tab === "logs" ? 8 : 6}
                        className="py-12 text-center text-sm text-muted-foreground"
                      >
                        {copy.loading}
                      </TableCell>
                    </TableRow>
                  )}
                  {!loading && !error && rows.length === 0 && (
                    <TableRow>
                      <TableCell
                        colSpan={tab === "logs" ? 8 : 6}
                        className="py-12 text-center text-sm text-muted-foreground"
                      >
                        {tab === "logs" ? copy.empty : copy.packetEmpty}
                      </TableCell>
                    </TableRow>
                  )}
                  {error && (
                    <TableRow>
                      <TableCell
                        colSpan={tab === "logs" ? 8 : 6}
                        className="py-12 text-center text-sm text-destructive"
                      >
                        {error}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
          </Card>
        </TabsContent>
      </Tabs>
      <Sheet open={selectedLog !== null} onOpenChange={(open) => !open && setSelectedLog(null)}>
        <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[48rem]! sm:max-w-[48rem]!">
          {selectedLog && selectedFields && (
            <>
              <SheetHeader className="border-b px-5 py-4">
                <div className="flex items-center gap-2">
                  <Badge>{selectedFields.protocol || copy.unknown}</Badge>
                  <BlueSeverityBadge severity={selectedLog.severity} locale={locale} />
                  <span className="ml-auto text-xs text-muted-foreground">
                    {blueDate(selectedLog.occurred_at, locale)}
                  </span>
                </div>
                <SheetTitle className="break-all">{selectedLog.event_type}</SheetTitle>
                <SheetDescription className="break-all">{selectedLog.message}</SheetDescription>
              </SheetHeader>
              <Tabs defaultValue="details" className="min-h-0 flex-1 gap-0">
                <TabsList className="mx-5 mt-4 grid w-auto grid-cols-2">
                  <TabsTrigger value="details">{copy.details}</TabsTrigger>
                  <TabsTrigger value="raw">{copy.raw}</TabsTrigger>
                </TabsList>
                <TabsContent value="details" className="min-h-0 overflow-auto p-5">
                  <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-2 text-sm">
                    {[
                      [copy.time, blueDate(selectedLog.occurred_at, locale)],
                      [copy.source, selectedLog.source],
                      [copy.origin, selectedFields.sourceEndpoint || "—"],
                      [copy.destination, selectedFields.destinationEndpoint || "—"],
                      [copy.protocol, selectedFields.protocol || "—"],
                      [copy.method, selectedFields.method || "—"],
                      [copy.host, selectedFields.host || "—"],
                      [copy.url, selectedFields.url || "—"],
                      [copy.status, selectedFields.status || "—"],
                      [copy.action, selectedFields.action || "—"],
                    ].map(([label, value]) => (
                      <React.Fragment key={label}>
                        <dt className="text-muted-foreground">{label}</dt>
                        <dd className="min-w-0 break-all font-medium">{value}</dd>
                      </React.Fragment>
                    ))}
                  </dl>
                  <div className="mt-5 flex gap-2">
                    <Button asChild variant="outline" size="sm">
                      <Link href={`/blue/events?event=${selectedLog.id}`}>{copy.viewEvent}</Link>
                    </Button>
                    {selectedLog.case_id && (
                      <Button asChild variant="outline" size="sm">
                        <Link href={`/blue/cases/detail?id=${selectedLog.case_id}`}>
                          {copy.case} #{selectedLog.case_id}
                        </Link>
                      </Button>
                    )}
                  </div>
                </TabsContent>
                <TabsContent value="raw" className="min-h-0 overflow-auto p-5">
                  <pre className="whitespace-pre-wrap break-all rounded-md border bg-muted/30 p-3 font-mono text-xs">
                    {JSON.stringify(selectedLog.raw, null, 2)}
                  </pre>
                </TabsContent>
              </Tabs>
            </>
          )}
        </SheetContent>
      </Sheet>
      <Sheet open={selectedPacket !== null} onOpenChange={(open) => !open && setSelectedPacket(null)}>
        <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[40rem]! sm:max-w-[40rem]!">
          {selectedPacket && (
            <>
              <SheetHeader className="border-b px-5 py-4">
                <SheetTitle>
                  {copy.packetCaptures} #{selectedPacket.id}
                </SheetTitle>
                <SheetDescription>{selectedPacket.asset_label}</SheetDescription>
              </SheetHeader>
              <div className="min-h-0 flex-1 space-y-5 overflow-auto p-5">
                <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-2 text-sm">
                  {[
                    [copy.asset, `${selectedPacket.asset_label} (#${selectedPacket.asset_id})`],
                    [copy.captureTime, blueDate(selectedPacket.created_at, locale)],
                    [
                      copy.interval,
                      `${blueDate(selectedPacket.start_at, locale)} – ${blueDate(selectedPacket.end_at, locale)}`,
                    ],
                    [copy.size, fmtBytes(selectedPacket.size)],
                    [copy.sha256, selectedPacket.sha256],
                    [copy.case, selectedPacket.case_id ? `#${selectedPacket.case_id}` : copy.noCase],
                  ].map(([label, value]) => (
                    <React.Fragment key={label}>
                      <dt className="text-muted-foreground">{label}</dt>
                      <dd className="min-w-0 break-all font-medium">{value}</dd>
                    </React.Fragment>
                  ))}
                </dl>
                <div className="flex flex-wrap gap-2">
                  <Button onClick={() => download(selectedPacket.id)}>
                    <DownloadIcon className="size-4" />
                    {copy.download}
                  </Button>
                  <Button asChild variant="outline">
                    <Link href={`/blue/assets?asset=${selectedPacket.asset_id}`}>
                      {copy.asset} #{selectedPacket.asset_id}
                    </Link>
                  </Button>
                  {selectedPacket.case_id && (
                    <Button asChild variant="outline">
                      <Link href={`/blue/cases/detail?id=${selectedPacket.case_id}`}>
                        {copy.case} #{selectedPacket.case_id}
                      </Link>
                    </Button>
                  )}
                </div>
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
