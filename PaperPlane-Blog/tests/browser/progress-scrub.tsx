import {useState} from 'react';
import {createRoot} from 'react-dom/client';
import PlaybackProgress from '../../src/features/music-player/components/PlaybackProgress';

function Fixture() {
    const [seconds, setSeconds] = useState(30);
    const [commits, setCommits] = useState(0);
    return <>
        <PlaybackProgress currentTime={seconds} duration={120} onSeek={percentage => {
            setCommits(count => count + 1);
            setSeconds(120 * percentage / 100);
        }}/>
        <output aria-label="定位次数">{commits}</output>
    </>;
}

createRoot(document.getElementById('root')!).render(<Fixture/>);
