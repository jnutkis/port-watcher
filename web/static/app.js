(function() {
    'use strict';

    const PORTS_POLL_INTERVAL = 1500;
    const EVENTS_POLL_INTERVAL = 3000;

    let portsData = [];
    let eventsData = [];
    let pendingKillPid = null;
    let pendingKillObservedIdentity = null;
    let portsTimer = null;
    let eventsTimer = null;

    const elements = {
        searchInput: null,
        nodeOnlyToggle: null,
        listeningOnlyToggle: null,
        refreshIndicator: null,
        portsBody: null,
        portsCount: null,
        eventsList: null,
        eventsCount: null,
        killModal: null,
        killPid: null,
        killProcess: null,
        killPort: null,
        killCancel: null,
        killConfirm: null,
        toastContainer: null
    };

    function init() {
        cacheElements();
        bindEvents();
        startPolling();
    }

    function cacheElements() {
        elements.searchInput = document.getElementById('search');
        elements.nodeOnlyToggle = document.getElementById('node-only');
        elements.listeningOnlyToggle = document.getElementById('listening-only');
        elements.refreshIndicator = document.getElementById('refresh-indicator');
        elements.portsBody = document.getElementById('ports-body');
        elements.portsCount = document.getElementById('ports-count');
        elements.eventsList = document.getElementById('events-list');
        elements.eventsCount = document.getElementById('events-count');
        elements.killModal = document.getElementById('kill-modal');
        elements.killPid = document.getElementById('kill-pid');
        elements.killProcess = document.getElementById('kill-process');
        elements.killPort = document.getElementById('kill-port');
        elements.killCancel = document.getElementById('kill-cancel');
        elements.killConfirm = document.getElementById('kill-confirm');
        elements.toastContainer = document.getElementById('toast-container');
    }

    function bindEvents() {
        elements.searchInput.addEventListener('input', renderPorts);
        elements.nodeOnlyToggle.addEventListener('change', renderPorts);
        elements.listeningOnlyToggle.addEventListener('change', renderPorts);
        elements.killCancel.addEventListener('click', hideKillModal);
        elements.killConfirm.addEventListener('click', executeKill);
        elements.killModal.addEventListener('click', function(e) {
            if (e.target === elements.killModal) {
                hideKillModal();
            }
        });
        document.addEventListener('keydown', function(e) {
            if (e.key === 'Escape' && elements.killModal.classList.contains('visible')) {
                hideKillModal();
            }
        });
    }

    function startPolling() {
        fetchPorts();
        fetchEvents();
        portsTimer = setInterval(fetchPorts, PORTS_POLL_INTERVAL);
        eventsTimer = setInterval(fetchEvents, EVENTS_POLL_INTERVAL);
    }

    async function fetchPorts() {
        setRefreshing(true);
        try {
            const response = await fetch('/api/ports');
            if (!response.ok) throw new Error('Failed to fetch ports');
            portsData = await response.json();
            renderPorts();
        } catch (error) {
            console.error('Error fetching ports:', error);
        } finally {
            setRefreshing(false);
        }
    }

    async function fetchEvents() {
        try {
            const response = await fetch('/api/events');
            if (!response.ok) throw new Error('Failed to fetch events');
            eventsData = await response.json();
            renderEvents();
        } catch (error) {
            console.error('Error fetching events:', error);
        }
    }

    function setRefreshing(isRefreshing) {
        if (isRefreshing) {
            elements.refreshIndicator.classList.add('refreshing');
            elements.refreshIndicator.querySelector('.refresh-text').textContent = 'Refreshing...';
        } else {
            elements.refreshIndicator.classList.remove('refreshing');
            elements.refreshIndicator.querySelector('.refresh-text').textContent = 'Live';
        }
    }

    function getFilters() {
        return {
            search: elements.searchInput.value.toLowerCase().trim(),
            nodeOnly: elements.nodeOnlyToggle.checked,
            listeningOnly: elements.listeningOnlyToggle.checked
        };
    }

    function filterPorts(ports, filters) {
        return ports.filter(function(port) {
            if (filters.nodeOnly && !port.isNode) {
                return false;
            }
            if (filters.listeningOnly && port.state !== 'LISTEN') {
                return false;
            }
            if (filters.search) {
                const searchTargets = [
                    String(port.localPort),
                    port.processName,
                    port.localAddress,
                    port.remoteAddress || '',
                    String(port.pid),
                    port.commandLine || ''
                ].map(function(s) { return s.toLowerCase(); });
                
                const matches = searchTargets.some(function(target) {
                    return target.indexOf(filters.search) !== -1;
                });
                if (!matches) return false;
            }
            return true;
        });
    }

    function renderPorts() {
        const filters = getFilters();
        const filtered = filterPorts(portsData, filters);
        
        elements.portsCount.textContent = filtered.length;

        if (filtered.length === 0) {
            const emptyMessage = portsData.length === 0 
                ? 'No ports detected' 
                : 'No matching ports';
            elements.portsBody.innerHTML = 
                '<tr class="empty-row">' +
                '<td colspan="8">' +
                '<div class="empty-state">' +
                '<span class="empty-icon">-</span>' +
                '<span>' + escapeHtml(emptyMessage) + '</span>' +
                '</div>' +
                '</td>' +
                '</tr>';
            return;
        }

        const rows = filtered.map(function(port) {
            return renderPortRow(port);
        }).join('');

        elements.portsBody.innerHTML = rows;
        bindKillButtons();
    }

    function renderPortRow(port) {
        const protoClass = port.protocol.toLowerCase();
        const stateClass = getStateClass(port.state);
        const stateDisplay = port.state || '-';
        
        const localAddr = formatAddress(port.localAddress, port.localPort);
        const remoteAddr = port.remoteAddress 
            ? formatAddress(port.remoteAddress, port.remotePort) 
            : '-';

        const nodeBadge = port.isNode
            ? '<span class="node-badge" title="' + escapeHtml(port.nodeReason || 'Node.js process') + '">Node</span>'
            : '';

        const commandDisplay = port.commandLine
            ? '<span class="command" title="' + escapeHtml(port.commandLine) + '">' + escapeHtml(truncate(port.commandLine, 50)) + '</span>'
            : '-';

        return '<tr data-pid="' + port.pid + '">' +
            '<td><span class="proto-badge ' + protoClass + '">' + escapeHtml(port.protocol) + '</span></td>' +
            '<td><span class="address">' + localAddr + '</span></td>' +
            '<td><span class="address">' + remoteAddr + '</span></td>' +
            '<td><span class="state-badge ' + stateClass + '">' + escapeHtml(stateDisplay) + '</span></td>' +
            '<td><span class="pid">' + port.pid + '</span></td>' +
            '<td>' +
                '<div class="process-cell">' +
                    '<span class="process-name">' + escapeHtml(port.processName || '-') + '</span>' +
                    nodeBadge +
                '</div>' +
            '</td>' +
            '<td>' + commandDisplay + '</td>' +
            '<td>' +
                '<button class="btn btn-kill" data-pid="' + port.pid + '" data-process="' + escapeHtml(port.processName) + '" data-port="' + port.localPort + '" data-observed-identity="' + escapeHtml(buildObservedIdentity(port)) + '">Kill</button>' +
            '</td>' +
            '</tr>';
    }

    function getStateClass(state) {
        if (!state) return 'default';
        const s = state.toLowerCase().replace(/_/g, '-');
        if (s === 'listen') return 'listen';
        if (s === 'established') return 'established';
        if (s === 'close-wait' || s === 'time-wait') return s;
        return 'default';
    }

    function formatAddress(address, port) {
        const addr = address || '0.0.0.0';
        return escapeHtml(addr) + ':<span class="port-num">' + escapeHtml(String(port)) + '</span>';
    }

    function bindKillButtons() {
        const buttons = elements.portsBody.querySelectorAll('.btn-kill');
        buttons.forEach(function(btn) {
            btn.addEventListener('click', function(e) {
                e.preventDefault();
                const pid = parseInt(btn.dataset.pid, 10);
                const processName = btn.dataset.process;
                const port = btn.dataset.port;
                const observedIdentity = btn.dataset.observedIdentity;
                showKillModal(pid, processName, port, observedIdentity);
            });
        });
    }

    function showKillModal(pid, processName, port, observedIdentity) {
        pendingKillPid = pid;
        pendingKillObservedIdentity = observedIdentity || null;
        elements.killPid.textContent = pid;
        elements.killProcess.textContent = processName || 'Unknown';
        elements.killPort.textContent = port || '-';
        elements.killModal.classList.add('visible');
        elements.killConfirm.focus();
    }

    function hideKillModal() {
        pendingKillPid = null;
        pendingKillObservedIdentity = null;
        elements.killModal.classList.remove('visible');
    }

    async function executeKill() {
        if (pendingKillPid === null || pendingKillObservedIdentity === null) return;

        const pid = pendingKillPid;
        const observedIdentity = pendingKillObservedIdentity;
        hideKillModal();

        elements.killConfirm.disabled = true;

        try {
            const response = await fetch('/api/processes/' + pid + '/kill', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    'X-Portwatch-Observed-Identity': observedIdentity
                }
            });

            const result = await response.json();

            if (response.ok && result.killed) {
                showToast('success', 'Process ' + pid + ' terminated successfully');
                await fetchPorts();
            } else {
                const message = result.message || 'Failed to terminate process';
                showToast('error', message);
            }
        } catch (error) {
            console.error('Error killing process:', error);
            showToast('error', 'Failed to terminate process: ' + error.message);
        } finally {
            elements.killConfirm.disabled = false;
        }
    }

    function renderEvents() {
        elements.eventsCount.textContent = eventsData.length;

        if (eventsData.length === 0) {
            elements.eventsList.innerHTML = 
                '<div class="empty-state">' +
                '<span class="empty-icon">-</span>' +
                '<span>No recent events</span>' +
                '</div>';
            return;
        }

        const items = eventsData.slice().reverse().map(function(event) {
            return renderEventItem(event);
        }).join('');

        elements.eventsList.innerHTML = items;
    }

    function renderEventItem(event) {
        const typeClass = event.type === 'opened' ? 'opened' : 'closed';
        const typeLabel = event.type === 'opened' ? 'Opened' : 'Closed';
        const time = formatTime(event.seenUnix);
        
        const record = event.record;
        const detail = record.processName + ' on port ' + record.localPort;

        return '<div class="event-item">' +
            '<span class="event-type ' + typeClass + '">' + escapeHtml(typeLabel) + '</span>' +
            '<span class="event-time">' + escapeHtml(time) + '</span>' +
            '<span class="event-detail">' + escapeHtml(detail) + '</span>' +
            '</div>';
    }

    function formatTime(unix) {
        if (!unix) return '-';
        const date = new Date(unix * 1000);
        const hours = String(date.getHours()).padStart(2, '0');
        const minutes = String(date.getMinutes()).padStart(2, '0');
        const seconds = String(date.getSeconds()).padStart(2, '0');
        return hours + ':' + minutes + ':' + seconds;
    }

    function buildObservedIdentity(port) {
        return [port.protocol, port.localAddress, port.localPort, port.pid, port.firstSeenUnix || 0].join('|');
    }

    function showToast(type, message) {
        const icon = type === 'success' ? '\u2713' : '\u2717';
        const toast = document.createElement('div');
        toast.className = 'toast ' + type;
        toast.innerHTML = '<span class="toast-icon">' + icon + '</span><span>' + escapeHtml(message) + '</span>';
        
        elements.toastContainer.appendChild(toast);

        setTimeout(function() {
            toast.style.opacity = '0';
            toast.style.transform = 'translateX(100%)';
            setTimeout(function() {
                if (toast.parentNode) {
                    toast.parentNode.removeChild(toast);
                }
            }, 300);
        }, 4000);
    }

    function escapeHtml(str) {
        if (str === null || str === undefined) return '';
        return String(str)
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;')
            .replace(/"/g, '&quot;')
            .replace(/'/g, '&#039;');
    }

    function truncate(str, maxLength) {
        if (!str) return '';
        if (str.length <= maxLength) return str;
        return str.substring(0, maxLength - 3) + '...';
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', init);
    } else {
        init();
    }
})();
