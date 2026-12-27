"use client"

import dynamic from "next/dynamic"

const Inner = dynamic(() => import("./CustomerTrackMapInner").then((m) => m.CustomerTrackMapInner), {
  ssr: false,
  loading: () => (
    <div className="grid h-[220px] place-items-center rounded-xl bg-muted/40" role="status">
      <p className="text-sm text-muted-foreground">Loading tracking map…</p>
    </div>
  ),
})

export function CustomerTrackMap({ latitude, longitude }: { latitude: number; longitude: number }) {
  return <Inner latitude={latitude} longitude={longitude} />
}
