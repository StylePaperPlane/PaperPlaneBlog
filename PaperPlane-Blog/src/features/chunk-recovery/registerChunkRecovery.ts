const RECOVERY_KEY = 'paperplane:chunk-recovery';
const RETRY_GAP_MS = 60_000;

export function registerChunkRecovery() {
    let reloading = false;

    window.addEventListener('vite:preloadError', event => {
        if (reloading) {
            event.preventDefault();
            return;
        }
        try {
            const now = Date.now();
            const lastAttempt = Number(sessionStorage.getItem(RECOVERY_KEY));
            if (lastAttempt && now - lastAttempt < RETRY_GAP_MS) return;
            sessionStorage.setItem(RECOVERY_KEY, String(now));
        } catch {
            // Without storage, a reload could repeat indefinitely.
            return;
        }
        reloading = true;
        event.preventDefault();
        window.location.reload();
    });
}
