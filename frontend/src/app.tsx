import { useState, useEffect } from "react";
import { GetMicrophones } from "../bindings/wisper/internal/recorder/service";
import { GetSettings, SaveSettings, GetHistory } from "../bindings/wisper/internal/config/service";

interface AudioDevice {
  id: string;
  name: string;
  isDefault: boolean;
}

interface Settings {
  microphoneId: string;
  microphoneName: string;
  startOnBoot: boolean;
  transcriptionLang: string;
}

interface HistoryEntry {
  timestamp: string;
  text: string;
}

export default function App() {
  const [activeTab, setActiveTab] = useState<"general" | "history" | "about">("general");
  const [microphones, setMicrophones] = useState<AudioDevice[]>([]);
  const [settings, setSettings] = useState<Settings>({
    microphoneId: "",
    microphoneName: "",
    startOnBoot: false,
    transcriptionLang: "auto",
  });
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [isLoggedIn, setIsLoggedIn] = useState(false);

  useEffect(() => {
    const init = async () => {
      try {
        if ((window as any).wails?.Events) {
          (window as any).wails.Events.On("auth-login-success", () => setIsLoggedIn(true));
          (window as any).wails.Events.On("auth-logout", () => setIsLoggedIn(false));
        }

        const loadedSettings = await GetSettings();
        if (loadedSettings) setSettings(loadedSettings as any);

        const mics = await GetMicrophones();
        if (mics) setMicrophones(mics as any);

        const loadedHistory = await GetHistory();
        if (loadedHistory) setHistory(loadedHistory as any);
      } catch (err) {
        console.error("Init failed:", err);
      }
    };
    init();
  }, []);

  const handleSettingChange = async (key: keyof Settings, value: any) => {
    const newSettings = { ...settings, [key]: value };
    setSettings(newSettings);
    try {
      await SaveSettings(newSettings as any);
    } catch (err) {
      console.error(err);
    }
  };

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100 font-mono flex flex-col">
      <header className="border-b border-zinc-800/50 p-6">
        <div className="flex items-center justify-between max-w-3xl mx-auto">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-white">wisper</h1>
            <p className="text-sm text-zinc-400 mt-1">global voice transcription</p>
          </div>
          <div className="flex items-center space-x-3 text-sm">
            <div className={`w-2 h-2 rounded-full ${isLoggedIn ? "bg-green-500" : "bg-red-500"}`} />
            <span className="text-zinc-400">{isLoggedIn ? "connected" : "offline"}</span>
          </div>
        </div>
      </header>

      <main className="flex-1 max-w-3xl w-full mx-auto p-6 grid grid-cols-12 gap-8">
        <aside className="col-span-3 space-y-2">
          <button onClick={() => setActiveTab("general")} className={`w-full text-left px-4 py-2 rounded-md text-sm transition-colors ${activeTab === "general" ? "bg-zinc-800 text-white" : "text-zinc-500 hover:text-zinc-300 hover:bg-zinc-900/50"}`}>general</button>
          <button onClick={() => setActiveTab("history")} className={`w-full text-left px-4 py-2 rounded-md text-sm transition-colors ${activeTab === "history" ? "bg-zinc-800 text-white" : "text-zinc-500 hover:text-zinc-300 hover:bg-zinc-900/50"}`}>history</button>
          <button onClick={() => setActiveTab("about")} className={`w-full text-left px-4 py-2 rounded-md text-sm transition-colors ${activeTab === "about" ? "bg-zinc-800 text-white" : "text-zinc-500 hover:text-zinc-300 hover:bg-zinc-900/50"}`}>about</button>
        </aside>

        <section className="col-span-9 bg-zinc-900/30 border border-zinc-800/50 rounded-lg p-6">
          {activeTab === "general" && (
            <div className="space-y-8 animate-in fade-in duration-200">
              <div className="space-y-3">
                <h3 className="text-sm font-semibold text-zinc-300 uppercase tracking-wider">Trigger</h3>
                <div className="flex items-center p-4 bg-zinc-900 border border-zinc-800 rounded-md">
                  <div className="flex-1">
                    <p className="text-sm text-zinc-300">Global Shortcut</p>
                    <p className="text-xs text-zinc-500 mt-1">Press to start/stop recording</p>
                  </div>
                  <div className="flex items-center space-x-1">
                    <kbd className="px-2 py-1 bg-zinc-800 border border-zinc-700 rounded text-xs text-zinc-300 shadow-sm">Ctrl</kbd>
                    <span className="text-zinc-600">+</span>
                    <kbd className="px-2 py-1 bg-zinc-800 border border-zinc-700 rounded text-xs text-zinc-300 shadow-sm">Alt</kbd>
                    <span className="text-zinc-600">+</span>
                    <kbd className="px-2 py-1 bg-zinc-800 border border-zinc-700 rounded text-xs text-zinc-300 shadow-sm">W</kbd>
                  </div>
                </div>
              </div>

              <div className="space-y-3">
                <h3 className="text-sm font-semibold text-zinc-300 uppercase tracking-wider">Hardware</h3>
                <div>
                  <label className="block text-sm text-zinc-400 mb-2">Input Device</label>
                  <select 
                    className="w-full bg-zinc-900 border border-zinc-800 rounded-md px-3 py-2 text-sm text-zinc-300 focus:outline-none focus:border-zinc-600"
                    value={settings.microphoneId}
                    onChange={(e) => handleSettingChange("microphoneId", e.target.value)}
                  >
                    <option value="">System Default</option>
                    {microphones.map(mic => (
                      <option key={mic.id} value={mic.id}>{mic.name}</option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="space-y-3">
                <h3 className="text-sm font-semibold text-zinc-300 uppercase tracking-wider">System</h3>
                <label className="flex items-center space-x-3 p-4 bg-zinc-900 border border-zinc-800 rounded-md cursor-pointer hover:bg-zinc-800/50 transition-colors">
                  <input 
                    type="checkbox" 
                    className="w-4 h-4 rounded bg-zinc-800 border-zinc-700 text-white focus:ring-0 focus:ring-offset-0"
                    checked={settings.startOnBoot}
                    onChange={(e) => handleSettingChange("startOnBoot", e.target.checked)}
                  />
                  <div className="flex-1">
                    <p className="text-sm text-zinc-300">Launch on startup</p>
                    <p className="text-xs text-zinc-500 mt-1">Start minimized in system tray</p>
                  </div>
                </label>
              </div>
            </div>
          )}

          {activeTab === "history" && (
            <div className="space-y-4 animate-in fade-in duration-200">
              <h3 className="text-sm font-semibold text-zinc-300 uppercase tracking-wider mb-6">Recent Transcriptions</h3>
              {history.length === 0 ? (
                <div className="text-center py-12 text-zinc-500 text-sm">No recent transcriptions found.</div>
              ) : (
                <div className="space-y-4">
                  {history.map((entry, i) => (
                    <div key={i} className="p-4 bg-zinc-900 border border-zinc-800 rounded-md">
                      <div className="text-xs text-zinc-500 mb-2">{new Date(entry.timestamp).toLocaleString()}</div>
                      <p className="text-sm text-zinc-300 leading-relaxed">{entry.text}</p>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}

          {activeTab === "about" && (
            <div className="space-y-6 animate-in fade-in duration-200">
              <div className="text-center py-8">
                <div className="w-16 h-16 mx-auto bg-white rounded-lg flex items-center justify-center mb-4">
                  <span className="text-black font-bold text-2xl">w</span>
                </div>
                <h2 className="text-xl font-bold text-white mb-2">wisper</h2>
                <p className="text-sm text-zinc-400">version 1.0.0</p>
              </div>
              <div className="text-sm text-zinc-500 text-center border-t border-zinc-800/50 pt-6">
                <p>System-tray-first voice transcription.</p>
                <p className="mt-2">Powered by ChatGPT Web API & Wails v3.</p>
              </div>
            </div>
          )}
        </section>
      </main>
    </div>
  );
}