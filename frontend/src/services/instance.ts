import { castapi, main, options } from "../../wailsjs/go/models";
import type { Source } from "./source";

// instanceService reaches one instance's history, media cache and web page
// downloads: this machine's through its bindings, a remote's over its HTTP
// API. Both answer in the remote API's shapes.

export interface HistoryEntry {
  path: string;
  name: string;
  timestamp: string;
  castOptions?: options.CastOptions;
}

export type CachePart = "transcoded" | "video" | "all";

export const instanceService = {
  async history(s: Source): Promise<HistoryEntry[]> {
    if (s.kind === "remote") {
      const { RemoteHistory } = await import("../../wailsjs/go/main/App");
      return await RemoteHistory(s.base, s.token);
    }
    const { GetHistory } = await import("../../wailsjs/go/main/App");
    return (await GetHistory()).map(
      ({ path, name, timestamp, castOptions }) => ({
        path,
        name,
        timestamp,
        castOptions,
      })
    );
  },

  // removeHistory removes one entry; "" clears the history.
  async removeHistory(s: Source, path: string): Promise<void> {
    if (s.kind === "remote") {
      const { RemoteRemoveHistory } = await import("../../wailsjs/go/main/App");
      return await RemoteRemoveHistory(s.base, s.token, path);
    }
    const { RemoveFromHistory, ClearHistory } = await import(
      "../../wailsjs/go/main/App"
    );
    return path === "" ? await ClearHistory() : await RemoveFromHistory(path);
  },

  async cacheStats(s: Source): Promise<castapi.CacheStats> {
    if (s.kind === "remote") {
      const { RemoteCacheStats } = await import("../../wailsjs/go/main/App");
      return await RemoteCacheStats(s.base, s.token);
    }
    const { GetCacheStats } = await import("../../wailsjs/go/main/App");
    return await GetCacheStats();
  },

  async clearCache(s: Source, part: CachePart): Promise<castapi.CacheStats> {
    if (s.kind === "remote") {
      const { RemoteClearCache } = await import("../../wailsjs/go/main/App");
      return await RemoteClearCache(s.base, s.token, part);
    }
    const app = await import("../../wailsjs/go/main/App");
    const clear = {
      transcoded: app.DeleteTranscodedCache,
      video: app.DeleteAllVideoCache,
      all: app.ClearCache,
    }[part];
    await clear();
    return await app.GetCacheStats();
  },

  // settings are all of this computer's, or the ones a remote instance shares.
  async settings(
    s: Source
  ): Promise<main.Settings | castapi.InstanceSettings> {
    if (s.kind === "remote") {
      const { RemoteSettings } = await import("../../wailsjs/go/main/App");
      return await RemoteSettings(s.base, s.token);
    }
    const { GetSettings } = await import("../../wailsjs/go/main/App");
    return await GetSettings();
  },

  async saveSettings(s: Source, settings: Record<string, any>): Promise<void> {
    if (s.kind === "remote") {
      const { RemoteUpdateSettings } = await import(
        "../../wailsjs/go/main/App"
      );
      return await RemoteUpdateSettings(
        s.base,
        s.token,
        settings as castapi.InstanceSettings
      );
    }
    const { UpdateSettings } = await import("../../wailsjs/go/main/App");
    return await UpdateSettings(settings as main.Settings);
  },

  // films lists every film downloaded to the instance, finished or not.
  async films(s: Source): Promise<castapi.Film[]> {
    if (s.kind === "remote") {
      const { RemoteFilms } = await import("../../wailsjs/go/main/App");
      return await RemoteFilms(s.base, s.token);
    }
    const { Films } = await import("../../wailsjs/go/main/App");
    return await Films();
  },

  // setFilmDownload continues or stops a film's download.
  async setFilmDownload(s: Source, url: string, start: boolean): Promise<void> {
    if (s.kind === "remote") {
      const { RemoteSetFilmDownload } = await import(
        "../../wailsjs/go/main/App"
      );
      return await RemoteSetFilmDownload(s.base, s.token, { url, start });
    }
    const { SetFilmDownload } = await import("../../wailsjs/go/main/App");
    return await SetFilmDownload({ url, start });
  },

  async deleteFilm(s: Source, url: string): Promise<void> {
    if (s.kind === "remote") {
      const { RemoteDeleteFilm } = await import("../../wailsjs/go/main/App");
      return await RemoteDeleteFilm(s.base, s.token, url);
    }
    const { DeleteFilm } = await import("../../wailsjs/go/main/App");
    return await DeleteFilm(url);
  },

  // exportSubtitles writes a media file's embedded subtitles beside it.
  async exportSubtitles(s: Source, path: string): Promise<void> {
    if (s.kind === "remote") {
      const { RemoteExportSubtitles } = await import(
        "../../wailsjs/go/main/App"
      );
      return await RemoteExportSubtitles(s.base, s.token, path);
    }
    const { ExportEmbeddedSubtitles } = await import(
      "../../wailsjs/go/main/App"
    );
    return await ExportEmbeddedSubtitles(path);
  },

  // translationPrompt is the prompt to paste into another model.
  async translationPrompt(
    s: Source,
    path: string,
    language: string
  ): Promise<string> {
    if (s.kind === "remote") {
      const { RemoteTranslationPrompt } = await import(
        "../../wailsjs/go/main/App"
      );
      return await RemoteTranslationPrompt(s.base, s.token, path, language);
    }
    const { GenerateTranslationPrompt } = await import(
      "../../wailsjs/go/main/App"
    );
    return await GenerateTranslationPrompt(path, language);
  },

  // sendTranslation stores that model's answer as subtitles.
  async sendTranslation(
    s: Source,
    path: string,
    language: string,
    answer: string
  ): Promise<string[]> {
    if (s.kind === "remote") {
      const { RemoteSendTranslation } = await import(
        "../../wailsjs/go/main/App"
      );
      return await RemoteSendTranslation(s.base, s.token, {
        id: path,
        language,
        answer,
      });
    }
    const { ProcessPastedTranslation } = await import(
      "../../wailsjs/go/main/App"
    );
    return await ProcessPastedTranslation(path, language, answer);
  },

  async setDownload(
    s: Source,
    req: castapi.DownloadRequest
  ): Promise<castapi.DownloadStatus> {
    if (s.kind === "remote") {
      const { RemoteSetDownload } = await import("../../wailsjs/go/main/App");
      return await RemoteSetDownload(s.base, s.token, req);
    }
    const { SetDownload } = await import("../../wailsjs/go/main/App");
    return await SetDownload(req);
  },

  async download(
    s: Source,
    url: string,
    type: string,
    track: number
  ): Promise<castapi.DownloadStatus> {
    if (s.kind === "remote") {
      const { RemoteDownload } = await import("../../wailsjs/go/main/App");
      return await RemoteDownload(s.base, s.token, url, type, track);
    }
    const { Download } = await import("../../wailsjs/go/main/App");
    return await Download(url, type, track);
  },
};
