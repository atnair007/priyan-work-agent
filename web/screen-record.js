/* Local-only demonstration capture. No requests, storage, or downloads. */
'use strict';

(() => {
  const root = document.getElementById('screenRecorder');
  if (!root) return;
  const maxTime = 30_000;
  const maxBytes = 12 * 1024 * 1024;
  const state = {
    waiting: false, generation: 0, stream: null, recorder: null, timer: 0,
    bytes: 0, chunks: [], url: '', discard: false, stopping: false,
  };

  function make(name, text='', className='') {
    const element = document.createElement(name);
    element.textContent = text;
    if (className) element.className = className;
    return element;
  }
  function button(text, className='quiet') {
    const element = make('button', text, className);
    element.type = 'button';
    return element;
  }

  const title = make('h2', 'സ്ക്രീൻ ഡെമോ · 30 സെക്കൻഡ് വരെ');
  const help = make('p', 'കൃത്രിമ ഡാറ്റയുള്ള ഒരു വിൻഡോ അല്ലെങ്കിൽ ടാബ് മാത്രം തിരഞ്ഞെടുക്കൂ. ലോഗിൻ, യഥാർത്ഥ രേഖ, പേരുകൾ എന്നിവ കാണിക്കുന്നതിന് മുമ്പ് റെക്കോർഡിങ് നിർത്തുക. ഓഡിയോ എടുക്കുന്നില്ല. വീഡിയോ ഈ ടാബിലെ പ്രിവ്യൂ മാത്രമാണ്; സേവ് ചെയ്യുകയോ അപ്‌ലോഡ് ചെയ്യുകയോ ഇല്ല.', 'hint');
  const label = make('label', '', 'check');
  const synthetic = make('input');
  synthetic.type = 'checkbox';
  label.append(synthetic, document.createTextNode('കാണിക്കുന്നത് പരീക്ഷണത്തിനുള്ള കൃത്രിമ ഡാറ്റ മാത്രമാണെന്ന് ഉറപ്പാക്കി.'));
  const row = make('div', '', 'buttons');
  const start = button('സ്ക്രീൻ റെക്കോർഡ്', 'secondary');
  const pause = button('താൽക്കാലികമായി നിർത്തുക');
  const stop = button('റെക്കോർഡിങ് നിർത്തുക');
  const cancel = button('റദ്ദാക്കുക');
  const discard = button('പ്രിവ്യൂ ഒഴിവാക്കുക');
  row.append(start, pause, stop, cancel, discard);
  const status = make('p', '', 'status');
  status.setAttribute('role', 'status');
  const preview = make('video');
  preview.controls = true;
  preview.playsInline = true;
  preview.preload = 'metadata';
  preview.className = 'screen-preview';
  preview.setAttribute('width', '520');
  preview.setAttribute('aria-label', 'പ്രാദേശിക സ്ക്രീൻ റെക്കോർഡിങ് പ്രിവ്യൂ');
  preview.hidden = true;
  root.append(title, help, label, row, status, preview);

  const supported = () => Boolean(navigator.mediaDevices?.getDisplayMedia && window.MediaRecorder);
  function note(text, error=false) {
    status.textContent = text;
    status.classList.toggle('error', error);
  }
  function controls() {
    const working = state.waiting || Boolean(state.recorder);
    start.disabled = !supported() || !synthetic.checked || working;
    pause.disabled = !state.recorder || state.stopping;
    pause.textContent = state.recorder?.state === 'paused' ? 'തുടരുക' : 'താൽക്കാലികമായി നിർത്തുക';
    stop.disabled = !state.recorder || state.stopping;
    cancel.disabled = !working;
    discard.disabled = !state.url || working;
  }
  function cleanPreview() {
    preview.pause();
    preview.removeAttribute('src');
    preview.load();
    preview.hidden = true;
    if (state.url) URL.revokeObjectURL(state.url);
    state.url = '';
  }
  function stopTracks(stream) {
    stream?.getTracks().forEach(track => track.stop());
  }
  function finish(keep, message='') {
    if (!keep) { state.discard = true; state.chunks = []; state.bytes = 0; }
    if (message) note(message);
    if (state.waiting) {
      state.waiting = false;
      // getDisplayMedia has no AbortSignal. Reject any delayed picker result.
      ++state.generation;
    }
    clearTimeout(state.timer);
    state.timer = 0;
    const recorder = state.recorder;
    if (recorder && recorder.state !== 'inactive') {
      state.stopping = true;
      try { recorder.stop(); } catch { state.recorder = null; state.stopping = false; }
    }
    stopTracks(state.stream);
    state.stream = null;
    controls();
  }

  synthetic.addEventListener('change', () => {
    if (!synthetic.checked) {
      finish(false, 'അനുമതി പിൻവലിച്ചു; റെക്കോർഡിങ് ഒഴിവാക്കി.');
      cleanPreview();
    }
    controls();
  });
  start.addEventListener('click', async () => {
    if (!supported() || !synthetic.checked || state.waiting || state.recorder) return;
    const generation = ++state.generation;
    state.waiting = true;
    state.discard = false;
    state.stopping = false;
    state.bytes = 0;
    state.chunks = [];
    controls();
    note('കൃത്രിമ ഡാറ്റയുള്ള വിൻഡോ അല്ലെങ്കിൽ ടാബ് തിരഞ്ഞെടുക്കൂ…');
    let stream;
    try {
      stream = await navigator.mediaDevices.getDisplayMedia({
        video: { frameRate: { ideal: 12, max: 15 } },
        audio: false,
        systemAudio: 'exclude',
        windowAudio: 'exclude',
        monitorTypeSurfaces: 'exclude',
        selfBrowserSurface: 'exclude',
      });
      if (generation !== state.generation || !synthetic.checked) {
        stopTracks(stream);
        return;
      }
      const [video] = stream.getVideoTracks();
      const surface = video?.getSettings().displaySurface;
      if (!video || !['window', 'browser'].includes(surface)) {
        stopTracks(stream);
        state.waiting = false;
        note('മുഴുവൻ സ്ക്രീൻ സ്വീകരിക്കുന്നില്ല. Edge അല്ലെങ്കിൽ Chrome-ൽ ഒരു വിൻഡോ അല്ലെങ്കിൽ ടാബ് തിരഞ്ഞെടുക്കൂ.', true);
        return;
      }
      // Defensive even if capture grants an audio track despite audio:false.
      for (const track of stream.getAudioTracks()) {
        stream.removeTrack(track);
        track.stop();
      }
      const mimeType = ['video/webm;codecs=vp8', 'video/webm', 'video/mp4']
        .find(type => MediaRecorder.isTypeSupported(type));
      const options = { videoBitsPerSecond: 1_450_000 };
      if (mimeType) options.mimeType = mimeType;
      const recorder = new MediaRecorder(stream, options);
      state.stream = stream;
      state.recorder = recorder;
      state.waiting = false;
      recorder.addEventListener('dataavailable', event => {
        if (state.discard || generation !== state.generation || !event.data.size) return;
        state.bytes += event.data.size;
        if (state.bytes > maxBytes) {
          finish(false, 'വീഡിയോ വലുപ്പപരിധി കവിഞ്ഞു; റെക്കോർഡിങ് ഒഴിവാക്കി.');
          return;
        }
        state.chunks.push(event.data);
      });
      recorder.addEventListener('pause', controls);
      recorder.addEventListener('resume', controls);
      recorder.addEventListener('error', () => finish(false, 'റെക്കോർഡിങ് പ്രവർത്തിച്ചില്ല.'));
      recorder.addEventListener('stop', () => {
        if (state.recorder !== recorder) return;
        clearTimeout(state.timer);
        state.timer = 0;
        stopTracks(state.stream);
        state.stream = null;
        state.stopping = false;
        state.recorder = null;
        if (!state.discard && generation === state.generation && state.bytes) {
          cleanPreview();
          const type = recorder.mimeType || state.chunks[0].type || 'video/webm';
          state.url = URL.createObjectURL(new Blob(state.chunks, {type}));
          preview.src = state.url;
          preview.hidden = false;
          note('പ്രിവ്യൂ തയ്യാറായി. വീഡിയോ അയച്ചിട്ടില്ല.');
        } else if (!state.discard) {
          note('റെക്കോർഡിങ്ങിൽ വീഡിയോ കിട്ടിയില്ല.', true);
        }
        state.chunks = [];
        state.bytes = 0;
        controls();
      });
      video.addEventListener('ended', () => {
        if (state.recorder === recorder) finish(true, 'സ്ക്രീൻ പങ്കിടൽ അവസാനിച്ചു.');
      }, {once:true});
      recorder.start(500);
      state.timer = setTimeout(() => finish(true, '30 സെക്കൻഡ് കഴിഞ്ഞു.'), maxTime);
      note('സ്ക്രീൻ റെക്കോർഡ് ചെയ്യുന്നു · ഓഡിയോ ഇല്ല');
    } catch {
      stopTracks(stream);
      if (generation === state.generation) {
        state.waiting = false;
        state.stream = null;
        state.recorder = null;
        note('റെക്കോർഡിങ് തുടങ്ങിയില്ല. സ്ക്രീൻ പങ്കിടാനുള്ള അനുമതിയും വിൻഡോ തിരഞ്ഞെടുപ്പും പരിശോധിക്കൂ.', true);
      }
    } finally {
      controls();
    }
  });
  pause.addEventListener('click', () => {
    const rec = state.recorder;
    if (state.stopping || !rec) return;
    try {
      if (rec.state === 'recording') {
        rec.pause();
        note('റെക്കോർഡിങ് താൽക്കാലികമായി നിർത്തി. സ്വകാര്യ വിവരങ്ങൾ തുറക്കുന്നതിന് മുമ്പ് Stop അമർത്തൂ.');
      } else if (rec.state === 'paused') {
        rec.resume();
        note('സ്ക്രീൻ റെക്കോർഡ് ചെയ്യുന്നു · ഓഡിയോ ഇല്ല');
      }
      controls();
    } catch {
      finish(false, 'റെക്കോർഡിങ് തുടരാനായില്ല; ഈ ടേക്ക് ഒഴിവാക്കി.');
    }
  });
  stop.addEventListener('click', () => finish(true, 'പ്രിവ്യൂ ഒരുക്കുന്നു…'));
  cancel.addEventListener('click', () => finish(false, 'ഈ റെക്കോർഡിങ് റദ്ദാക്കി.'));
  discard.addEventListener('click', () => {
    cleanPreview();
    note('പ്രിവ്യൂ ഈ ടാബിൽ നിന്ന് ഒഴിവാക്കി.');
    controls();
  });
  window.addEventListener('pagehide', () => {
    finish(false);
    cleanPreview();
  });
  if (!supported()) note('ഈ ബ്രൗസറിൽ സ്ക്രീൻ റെക്കോർഡിങ് ലഭ്യമല്ല. പുതിയ Edge അല്ലെങ്കിൽ Chrome ഉപയോഗിക്കൂ.', true);
  controls();
})();
