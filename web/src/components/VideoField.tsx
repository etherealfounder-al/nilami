import { useState } from "react";
import { api } from "../lib/api";
import { Field, inputCls } from "./form";

type Presigned = { upload_url: string; public_url: string };

/**
 * A walkthrough: either a link to one, or a file sent straight to storage.
 *
 * The link stays, and stays first. A notice whose video is already on YouTube
 * costs this project nothing to show and the officer nothing to produce, and
 * the server renders a player for it without any file changing hands.
 *
 * Uploading is for the case the link does not cover: an officer standing at
 * the property with a phone, no channel to post to, and a notice that is more
 * convincing with thirty seconds of the building than with any number of
 * photographs. Both end up in the same column, because the public page
 * resolves whatever is in it — a recognised player, a file it can play, or
 * nothing at all.
 */

/** What a browser will PUT in one request without the upload becoming its own
 *  retry problem. Beyond this a link is the better answer. */
const MAX_BYTES = 200 * 1024 * 1024;

const ACCEPT = "video/mp4,video/webm,video/quicktime";

/*
 * XHR rather than fetch, only here.
 *
 * fetch cannot report how much of a request body has been sent, which is
 * tolerable for a photograph and not for a file a hundred times larger: on a
 * connection at the property, a two-minute upload with no indication of
 * movement is indistinguishable from one that has failed, and gets cancelled
 * and restarted until it does.
 */
function putWithProgress(
  url: string,
  file: File,
  onProgress: (fraction: number) => void
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.setRequestHeader("Content-Type", file.type);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded / e.total);
    };
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300
        ? resolve()
        : reject(new Error(`storage refused the upload (${xhr.status})`));
    xhr.onerror = () =>
      reject(new Error("The connection dropped before the video finished."));
    xhr.onabort = () => reject(new Error("The upload was cancelled."));
    xhr.send(file);
  });
}

const mb = (bytes: number) => `${Math.round(bytes / (1024 * 1024))} MB`;

export function VideoField({ value }: { value: string | null | undefined }) {
  const [url, setUrl] = useState(value ?? "");
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function upload(files: FileList | null) {
    const file = files?.[0];
    if (!file) return;
    setError(null);

    if (!file.type.startsWith("video/")) {
      setError("That file is not a video.");
      return;
    }
    if (file.size > MAX_BYTES) {
      setError(
        `That video is ${mb(file.size)}. The limit here is ${mb(MAX_BYTES)} — ` +
          "put a longer walkthrough on YouTube and paste the link instead."
      );
      return;
    }

    setProgress(0);
    try {
      const signed = await api<Presigned>("/v1/admin/uploads", {
        method: "POST",
        body: { kind: "video", content_type: file.type },
      });
      await putWithProgress(signed.upload_url, file, setProgress);
      setUrl(signed.public_url);
    } catch (e) {
      setError(e instanceof Error ? e.message : "The upload failed.");
    } finally {
      setProgress(null);
    }
  }

  const busy = progress !== null;
  const pct = Math.round((progress ?? 0) * 100);

  return (
    <Field
      label="Video (YouTube, Vimeo, or a file you upload)"
      as="div"
      hint={`MP4, WebM or QuickTime, up to ${mb(MAX_BYTES)}. A link costs nothing to show.`}
    >
      <input
        name="video_url"
        type="url"
        value={url}
        onInput={(e) => setUrl((e.target as HTMLInputElement).value)}
        placeholder="https://"
        class={inputCls}
      />

      <div class="mt-2 flex flex-wrap items-center gap-3">
        <label class={`btn btn-quiet ${busy ? "cursor-wait opacity-60" : "cursor-pointer"}`}>
          {busy ? `Uploading… ${pct}%` : "Upload a video"}
          <input
            type="file"
            accept={ACCEPT}
            disabled={busy}
            class="sr-only"
            onChange={(e) => {
              const input = e.currentTarget as HTMLInputElement;
              void upload(input.files);
              // Cleared so choosing the same file twice fires again.
              input.value = "";
            }}
          />
        </label>

        {url && !busy && (
          <button
            type="button"
            onClick={() => { setUrl(""); setError(null); }}
            class="text-sm text-content-faint underline-offset-4 transition-colors hover:text-bad hover:underline"
          >
            Remove
          </button>
        )}
      </div>

      {busy && (
        <div class="mt-2 h-1 w-full overflow-hidden rounded-full bg-surface-sunken" role="progressbar"
             aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
          <div class="h-full bg-accent transition-[width] duration-200" style={{ width: `${pct}%` }} />
        </div>
      )}

      {error && (
        <p class="mt-2 rounded-lg border border-bad/30 bg-bad-wash px-4 py-3 text-sm text-bad">{error}</p>
      )}

      {/* Played here rather than only on the public page: a file that uploaded
          but will not play is worth discovering now. */}
      {url && !busy && /\.(mp4|webm|mov|ogg|ogv)(\?|$)/i.test(url) && (
        <video src={url} controls preload="metadata"
               class="mt-3 aspect-video w-full rounded-lg border border-line bg-surface-sunken object-contain" />
      )}
    </Field>
  );
}
