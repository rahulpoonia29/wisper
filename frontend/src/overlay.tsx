import { useState, useEffect } from "react";
import { Events } from "@wailsio/runtime";

export default function Overlay() {
  const [volumes, setVolumes] = useState<number[]>(Array(20).fill(0));
  const [processing, setProcessing] = useState(false);

  useEffect(() => {
    const unsubAudio = Events.On("audio-level", (event) => {
      let vol = 0;
      if (Array.isArray(event.data) && typeof event.data[0] === "number") {
        vol = event.data[0];
      } else if (typeof event.data === "number") {
        vol = event.data;
      }

      setVolumes((prev) => {
        const next = [...prev];
        next.shift();
        // Scale volume. Average speech RMS is often 0.05 - 0.2.
        next.push(vol * 300);
        return next;
      });
      setProcessing(false);
    });

    const unsubStart = Events.On("recording-start", () => {
      setProcessing(false);
      setVolumes(Array(20).fill(0));
    });

    const unsubStop = Events.On("recording-stop", () => {
      setProcessing(true);
    });

    return () => {
      unsubAudio();
      unsubStart();
      unsubStop();
    };
  }, []);

  return (
    <div className="w-screen h-screen bg-[#1e1e1e]/90 backdrop-blur-md rounded-2xl border border-white/10 flex items-center justify-center overflow-hidden shadow-2xl relative px-3">
      {processing ? (
        <div className="flex items-center space-x-0.75">
          {Array.from({ length: 6 }).map((_, i) => (
            <div
              key={i}
              className="w-0.75 rounded-sm bg-zinc-400"
              style={{
                height: "18px",
                animation: `pulse-bar 1.2s ease-in-out ${i * 0.15}s infinite`,
              }}
            />
          ))}
          <style>{`
            @keyframes pulse-bar {
              0%, 100% { opacity: 0.25; transform: scaleY(0.4); }
              50% { opacity: 0.9; transform: scaleY(1); }
            }
          `}</style>
        </div>
      ) : (
        <div className="flex items-center justify-center w-full space-x-0.75 py-2">
          {volumes.map((vol, i) => {
            const height = Math.max(3, Math.min(25, 3 + vol));
            const active = vol > 0.5;
            return (
              <div
                key={i}
                className="w-0.75 rounded-sm transition-all duration-100 ease-linear"
                style={{
                  height: `${height}px`,
                  backgroundColor: active ? "#e2e8f0" : "#64748b",
                  opacity: active ? 1 : 0.5,
                }}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}
