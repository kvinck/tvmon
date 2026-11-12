import { IconAntenna } from "@tabler/icons-react";
import L from "leaflet";
import { useEffect, useMemo, useRef } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MapContainer, Marker, Polyline, Popup, TileLayer, useMap, useMapEvents } from "react-leaflet";
import TowerDetails from "@/components/map/TowerDetails";
import { TowerPill } from "@/components/map/TowerIcon";
import { GeoPoint } from "@/types/api";
import { Tower } from "@/utils/geo";

// The contiguous United States, shown until there is anything to place.
const DEFAULT_CENTER: L.LatLngTuple = [39.8, -98.6];
const DEFAULT_ZOOM = 4;

const latLng = (p: GeoPoint): L.LatLngTuple => [p.lat, p.lon];

// Leaflet places marker HTML in a box of iconSize anchored at the point; a
// zero-size box lets the content size itself and center with CSS instead.
const markerIcon = (html: string) => L.divIcon({ html, className: "tv-marker", iconSize: [0, 0] });

const receiverIcon = markerIcon(
  renderToStaticMarkup(
    <span className="tv-receiver">
      <IconAntenna size={16} aria-hidden />
    </span>,
  ),
);

/** Fits the view to the given points whenever the set of points changes. */
function FitToPoints({ points }: { points: GeoPoint[] }) {
  const map = useMap();
  const fitted = useRef("");
  const key = points.map((p) => `${p.lat},${p.lon}`).join(";");
  useEffect(() => {
    if (key === fitted.current || points.length === 0) return;
    fitted.current = key;
    if (points.length === 1) {
      map.setView(latLng(points[0]!), 10);
    } else {
      map.fitBounds(L.latLngBounds(points.map(latLng)), { padding: [40, 40], maxZoom: 12 });
    }
  }, [map, key, points]);
  return null;
}

/** A tower's marker, keeping its icon while the markup is unchanged so Leaflet doesn't rebuild it. */
function TowerMarker({ tower }: { tower: Tower }) {
  const html = renderToStaticMarkup(<TowerPill tower={tower} />);
  const icon = useMemo(() => markerIcon(html), [html]);
  return (
    <Marker position={latLng(tower.point)} icon={icon} riseOnHover>
      <Popup maxHeight={360}>
        <TowerDetails tower={tower} />
      </Popup>
    </Marker>
  );
}

function ClickToPick({ onPick }: { onPick: (point: GeoPoint) => void }) {
  useMapEvents({
    click: (e) => {
      const { lat, lng } = e.latlng.wrap();
      onPick({ lat, lon: lng });
    },
  });
  return null;
}

interface StreetMapProps {
  receiver: GeoPoint | null;
  towers: Tower[];
  /** Set while the user is choosing the receiver's location. */
  onPick: ((point: GeoPoint) => void) | null;
}

/** OpenStreetMap with each tower and a sight line from the receiver. */
export default function StreetMap({ receiver, towers, onPick }: StreetMapProps) {
  const points = towers.map((t) => t.point);
  if (receiver) points.push(receiver);
  return (
    <div className={onPick ? "tv-map tv-picking" : "tv-map"}>
      <MapContainer center={DEFAULT_CENTER} zoom={DEFAULT_ZOOM} style={{ height: "100%", minHeight: 460 }}>
        <TileLayer
          url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          maxZoom={19}
        />
        <FitToPoints points={points} />
        {onPick && <ClickToPick onPick={onPick} />}
        {receiver &&
          towers.map((t) => (
            <Polyline
              key={`ray-${t.point.lat},${t.point.lon}`}
              positions={[latLng(receiver), latLng(t.point)]}
              // Leaflet applies className only when it creates a path, so it
              // goes in the constructor options rather than pathOptions.
              className="tv-ray"
              weight={1.5}
              interactive={false}
            />
          ))}
        {towers.map((t) => (
          <TowerMarker key={`${t.point.lat},${t.point.lon}`} tower={t} />
        ))}
        {receiver && <Marker position={latLng(receiver)} icon={receiverIcon} title="Your antenna" />}
      </MapContainer>
    </div>
  );
}
