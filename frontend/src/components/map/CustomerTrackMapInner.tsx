"use client"

import { useEffect } from "react"
import { CircleMarker, MapContainer, TileLayer, useMap } from "react-leaflet"
import "leaflet/dist/leaflet.css"

function Recenter({ latitude, longitude }: { latitude: number; longitude: number }) {
  const map = useMap()
  useEffect(() => {
    map.invalidateSize()
    map.setView([latitude, longitude], 8, { animate: false })
  }, [map, latitude, longitude])
  return null
}

export function CustomerTrackMapInner({ latitude, longitude }: { latitude: number; longitude: number }) {
  return (
    <div className="relative isolate h-[220px] overflow-hidden rounded-xl border border-border bg-muted" aria-label="Shipment map">
      <MapContainer
        center={[latitude, longitude]}
        zoom={8}
        zoomControl
        dragging
        scrollWheelZoom={false}
        doubleClickZoom={false}
        className="size-full"
      >
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
          className="map-tiles"
        />
        <Recenter latitude={latitude} longitude={longitude} />
        <CircleMarker
          center={[latitude, longitude]}
          radius={9}
          pathOptions={{
            color: "var(--card)",
            fillColor: "var(--primary)",
            fillOpacity: 1,
            weight: 2,
          }}
        />
      </MapContainer>
    </div>
  )
}
