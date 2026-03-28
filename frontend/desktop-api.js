/**
 * PortWatch Desktop API Adapter
 *
 * This module provides a thin adapter layer between the UI and the Wails-bound
 * Go backend methods. It exposes the same interface expected by the UI while
 * abstracting the Wails binding path.
 *
 * Transport adapter validation: This adapter is validated through:
 * 1. Go-side bridge tests (app_test.go) which verify GetPorts, GetEvents,
 *    and KillProcess behavior including guarded kill semantics
 * 2. Desktop smoke checks via `wails dev` confirming end-to-end data flow
 *
 * No JS test runner is added in this phase per plan allowance.
 */
(function() {
    'use strict';

    /**
     * Get the Wails runtime bindings for the App struct.
     * Wails generates these bindings at window.go.main.App
     */
    function getWailsBindings() {
        if (typeof window !== 'undefined' && window.go && window.go.main && window.go.main.App) {
            return window.go.main.App;
        }
        return null;
    }

    /**
     * Check if we're running in Wails desktop mode with bindings available.
     * This returns true only if the actual Wails Go bindings exist.
     */
    function isDesktopMode() {
        return getWailsBindings() !== null;
    }

    /**
     * Verify that Wails bindings are available.
     * Returns true if bindings exist, false otherwise.
     */
    function hasWailsBindings() {
        return getWailsBindings() !== null;
    }

    /**
     * Get all current port records from the backend.
     * @returns {Promise<Array>} Array of port records
     */
    async function getPorts() {
        const bindings = getWailsBindings();
        if (!bindings) {
            throw new Error('Wails bindings not available - desktop mode required');
        }
        return await bindings.GetPorts();
    }

    /**
     * Get recent events from the backend.
     * @returns {Promise<Array>} Array of events
     */
    async function getEvents() {
        const bindings = getWailsBindings();
        if (!bindings) {
            throw new Error('Wails bindings not available - desktop mode required');
        }
        return await bindings.GetEvents();
    }

    /**
     * Kill a process with guarded identity verification.
     * The observedIdentity must match the current state of the process
     * on the backend, otherwise the kill will be rejected.
     *
     * @param {number} pid - Process ID to kill
     * @param {string} observedIdentity - Identity string built from port record state
     * @returns {Promise<Object>} Kill result with killed status and message
     */
    async function killProcess(pid, observedIdentity) {
        const bindings = getWailsBindings();
        if (!bindings) {
            throw new Error('Wails bindings not available - desktop mode required');
        }
        return await bindings.KillProcess(pid, observedIdentity);
    }

    /**
     * Build the observed identity string from a port record.
     * This must match the Go-side observedIdentityForRecord function:
     *   fmt.Sprintf("%s|%d", record.IdentityKey(), record.FirstSeenUnix)
     * where IdentityKey is:
     *   fmt.Sprintf("%s|%s|%d|%d", Protocol, LocalAddress, LocalPort, PID)
     *
     * Final format: protocol|localAddress|localPort|pid|firstSeenUnix
     *
     * @param {Object} port - Port record from getPorts()
     * @returns {string} Identity string for guarded kill verification
     */
    function buildObservedIdentity(port) {
        return [
            port.protocol,
            port.localAddress,
            port.localPort,
            port.pid,
            port.firstSeenUnix || 0
        ].join('|');
    }

    // Export the desktop API
    window.PortWatchDesktopAPI = {
        isDesktopMode: isDesktopMode,
        hasWailsBindings: hasWailsBindings,
        getPorts: getPorts,
        getEvents: getEvents,
        killProcess: killProcess,
        buildObservedIdentity: buildObservedIdentity
    };
})();
