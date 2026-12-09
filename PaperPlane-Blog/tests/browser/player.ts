import {prepareTrackPlayback} from '../../src/features/secure-media/playback/preparePlayback';
import type {PreparedAudioSource} from '../../src/features/music-player/model/types';
import type {MusicTrack} from '../../src/interface/MusicType';
const audio = document.querySelector('audio')!;
let source: PreparedAudioSource | undefined;
const signal = new AbortController();
const params = new URLSearchParams(location.search);
document.querySelector('button')!.onclick = () => {void start().catch(error => {document.querySelector('#status')!.textContent = String(error);});};
async function start() {
    const response = await fetch('/v2/catalog');
    const catalog = await response.json();
    const track: MusicTrack = catalog.data.tracks.find((track: MusicTrack) => track.title === `Fixture ${params.get('format') ?? 'mp3'}`);
    source?.release();source = await prepareTrackPlayback(track, signal.signal);
    source.attach?.(audio);audio.src = source.url;audio.load();
    await source.ready;
    void source.completed?.catch(error => {document.querySelector('#status')!.textContent = error.message;});
    await audio.play();document.querySelector('#status')!.textContent = 'playing';
}
Object.assign(window, {playbackTest: {
    seek: async (seconds: number) => {if (!source?.seek) throw new Error('no source');audio.currentTime = await source.seek(seconds);},
    release: () => {source?.release();audio.pause();audio.removeAttribute('src');audio.load();},
}});
