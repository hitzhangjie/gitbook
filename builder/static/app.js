function notifyGitbookPage() {
    window.dispatchEvent(new CustomEvent('gitbook:page'));
}

// Reader settings: sidebar widths, sidebar visibility and scroll memory,
// persisted in localStorage
(function() {
    const STORAGE_KEY = 'gitbook.settings';
    const DEFAULTS = {
        navWidth: 250,
        tocWidth: 250,
        rememberScroll: true,
        navCollapsed: false,
        tocCollapsed: false
    };
    const MIN = 150;
    const MAX = 500;

    function clamp(n) {
        n = Number(n);
        if (!Number.isFinite(n)) return null;
        return Math.max(MIN, Math.min(MAX, Math.round(n)));
    }

    function load() {
        try {
            const raw = localStorage.getItem(STORAGE_KEY);
            if (!raw) return { ...DEFAULTS };
            const data = JSON.parse(raw);
            return {
                navWidth: clamp(data.navWidth) || DEFAULTS.navWidth,
                tocWidth: clamp(data.tocWidth) || DEFAULTS.tocWidth,
                // Missing on settings saved by older versions: default to on
                rememberScroll: data.rememberScroll !== false,
                // Missing on settings saved by older versions: default to shown
                navCollapsed: data.navCollapsed === true,
                tocCollapsed: data.tocCollapsed === true
            };
        } catch (e) {
            return { ...DEFAULTS };
        }
    }

    let current = load();

    function persist() {
        try {
            localStorage.setItem(STORAGE_KEY, JSON.stringify({
                navWidth: current.navWidth,
                tocWidth: current.tocWidth,
                rememberScroll: current.rememberScroll,
                navCollapsed: current.navCollapsed,
                tocCollapsed: current.tocCollapsed
            }));
        } catch (e) {}
    }

    function syncControls() {
        const nav = document.getElementById('setting-nav-width');
        const toc = document.getElementById('setting-toc-width');
        const navValue = document.getElementById('setting-nav-width-value');
        const tocValue = document.getElementById('setting-toc-width-value');
        const remember = document.getElementById('setting-remember-scroll');
        const showNav = document.getElementById('setting-show-nav');
        const showToc = document.getElementById('setting-show-toc');
        const toggleLeft = document.getElementById('toggle-left');
        const toggleRight = document.getElementById('toggle-right');
        if (nav) nav.value = String(current.navWidth);
        if (toc) toc.value = String(current.tocWidth);
        if (navValue) navValue.textContent = current.navWidth + 'px';
        if (tocValue) tocValue.textContent = current.tocWidth + 'px';
        if (remember) remember.checked = current.rememberScroll;
        if (showNav) showNav.checked = !current.navCollapsed;
        if (showToc) showToc.checked = !current.tocCollapsed;
        if (toggleLeft) toggleLeft.setAttribute('aria-expanded', String(!current.navCollapsed));
        if (toggleRight) toggleRight.setAttribute('aria-expanded', String(!current.tocCollapsed));
    }

    function applyLayout() {
        const root = document.documentElement;
        root.style.setProperty('--sidebar-left-width', current.navWidth + 'px');
        root.style.setProperty('--sidebar-right-width', current.tocWidth + 'px');
        root.classList.toggle('nav-collapsed', current.navCollapsed);
        root.classList.toggle('toc-collapsed', current.tocCollapsed);
        syncControls();
        window.dispatchEvent(new Event('resize'));
    }

    function setWidth(side, width, shouldPersist) {
        const value = clamp(width);
        if (value == null) return null;
        if (side === 'left') {
            current.navWidth = value;
        } else {
            current.tocWidth = value;
        }
        applyLayout();
        if (shouldPersist) persist();
        return value;
    }

    function isCollapsed(side) {
        return side === 'left' ? current.navCollapsed : current.tocCollapsed;
    }

    function setCollapsed(side, collapsed, shouldPersist) {
        if (side === 'left') {
            current.navCollapsed = !!collapsed;
        } else {
            current.tocCollapsed = !!collapsed;
        }
        applyLayout();
        if (shouldPersist) persist();
    }

    // Collapse/expand from a toggle button; move focus to the control that
    // replaced the one just used, since the original becomes hidden.
    function toggleSidebar(side, collapsed) {
        if (typeof collapsed !== 'boolean') collapsed = !isCollapsed(side);
        setCollapsed(side, collapsed, true);
        const target = document.getElementById((collapsed ? 'restore-' : 'toggle-') + side);
        if (target) target.focus();
    }

    function setRememberScroll(enabled, shouldPersist) {
        current.rememberScroll = !!enabled;
        // Turning the setting off discards what was remembered while it was on
        if (!current.rememberScroll && typeof window.gitbookClearScrollMemory === 'function') {
            window.gitbookClearScrollMemory();
        }
        if (shouldPersist) persist();
    }

    function reset() {
        current = { ...DEFAULTS };
        try {
            localStorage.removeItem(STORAGE_KEY);
        } catch (e) {}
        if (typeof window.gitbookClearScrollMemory === 'function') {
            window.gitbookClearScrollMemory();
        }
        applyLayout();
    }

    function initPanel() {
        const openBtn = document.getElementById('settings-btn');
        const overlay = document.getElementById('settings-overlay');
        const closeBtn = document.getElementById('settings-close');
        const resetBtn = document.getElementById('settings-reset');
        const nav = document.getElementById('setting-nav-width');
        const toc = document.getElementById('setting-toc-width');
        const remember = document.getElementById('setting-remember-scroll');
        const panel = document.getElementById('settings-panel');
        if (!openBtn || !overlay || !panel) return;

        function open() {
            syncControls();
            overlay.hidden = false;
            if (closeBtn) closeBtn.focus();
        }

        function close() {
            overlay.hidden = true;
            // The settings button is hidden while the left sidebar is collapsed
            const target = current.navCollapsed ? document.getElementById('restore-left') : openBtn;
            if (target) target.focus();
        }

        openBtn.addEventListener('click', open);
        if (closeBtn) closeBtn.addEventListener('click', close);
        if (resetBtn) resetBtn.addEventListener('click', reset);

        overlay.addEventListener('click', function(e) {
            if (e.target === overlay) close();
        });

        document.addEventListener('keydown', function(e) {
            if (e.key === 'Escape' && !overlay.hidden) {
                e.preventDefault();
                close();
            }
        });

        if (nav) {
            nav.addEventListener('input', function() {
                setWidth('left', this.value, true);
            });
        }
        if (toc) {
            toc.addEventListener('input', function() {
                setWidth('right', this.value, true);
            });
        }
        if (remember) {
            remember.addEventListener('change', function() {
                setRememberScroll(this.checked, true);
            });
        }
    }

    function initSidebarToggles() {
        const showNav = document.getElementById('setting-show-nav');
        const showToc = document.getElementById('setting-show-toc');

        const toggleLeft = document.getElementById('toggle-left');
        const toggleRight = document.getElementById('toggle-right');
        const restoreLeft = document.getElementById('restore-left');
        const restoreRight = document.getElementById('restore-right');

        if (toggleLeft) {
            toggleLeft.addEventListener('click', function() {
                toggleSidebar('left', true);
            });
        }
        if (toggleRight) {
            toggleRight.addEventListener('click', function() {
                toggleSidebar('right', true);
            });
        }
        if (restoreLeft) {
            restoreLeft.addEventListener('click', function() {
                toggleSidebar('left', false);
            });
        }
        if (restoreRight) {
            restoreRight.addEventListener('click', function() {
                toggleSidebar('right', false);
            });
        }
        // In the settings panel the checkbox itself keeps focus, so collapse
        // without moving focus to the sidebar controls.
        if (showNav) {
            showNav.addEventListener('change', function() {
                setCollapsed('left', !this.checked, true);
            });
        }
        if (showToc) {
            showToc.addEventListener('change', function() {
                setCollapsed('right', !this.checked, true);
            });
        }
    }

    applyLayout();
    initPanel();
    initSidebarToggles();

    window.gitbookSettings = {
        setWidth: setWidth,
        setCollapsed: setCollapsed,
        setRememberScroll: setRememberScroll,
        persist: persist,
        isScrollMemoryEnabled: function() {
            return current.rememberScroll;
        },
        isSidebarCollapsed: isCollapsed,
        get: function() {
            return {
                navWidth: current.navWidth,
                tocWidth: current.tocWidth,
                rememberScroll: current.rememberScroll,
                navCollapsed: current.navCollapsed,
                tocCollapsed: current.tocCollapsed
            };
        }
    };
})();

// Resizer functionality
(function() {
    let isResizing = false;
    let currentResizer = null;
    let startX = 0;
    let startWidth = 0;

    function updateResizerPosition(resizer, sidebar) {
        const sidebarRect = sidebar.getBoundingClientRect();
        const isLeft = sidebar.classList.contains('sidebar-left');
        
        if (isLeft) {
            resizer.style.left = (sidebarRect.right - 2) + 'px';
        } else {
            resizer.style.left = (sidebarRect.left - 2) + 'px';
        }
        resizer.style.top = sidebarRect.top + 'px';
        resizer.style.height = sidebarRect.height + 'px';
    }

    function initResizer(resizerId, sidebarId, isLeft) {
        const resizer = document.getElementById(resizerId);
        const sidebar = document.getElementById(sidebarId);
        
        if (!resizer || !sidebar) return;

        // Update position initially
        updateResizerPosition(resizer, sidebar);

        // Update position on scroll
        sidebar.addEventListener('scroll', function() {
            if (!isResizing) {
                updateResizerPosition(resizer, sidebar);
            }
        });

        // Update position on window resize
        window.addEventListener('resize', function() {
            if (!isResizing) {
                updateResizerPosition(resizer, sidebar);
            }
        });

        resizer.addEventListener('mousedown', function(e) {
            isResizing = true;
            currentResizer = resizer;
            startX = e.clientX;
            startWidth = sidebar.offsetWidth;
            document.body.style.cursor = 'col-resize';
            resizer.classList.add('resizing');
            e.preventDefault();
        });
    }

    document.addEventListener('mousemove', function(e) {
        if (!isResizing || !currentResizer) return;

        const sidebar = document.getElementById(
            currentResizer.id === 'resizer-left' ? 'sidebar-left' : 'sidebar-right'
        );
        if (!sidebar) return;

        const isLeft = sidebar.classList.contains('sidebar-left');
        const deltaX = isLeft ? (e.clientX - startX) : (startX - e.clientX);
        const newWidth = Math.max(150, Math.min(500, startWidth + deltaX));

        if (window.gitbookSettings) {
            window.gitbookSettings.setWidth(isLeft ? 'left' : 'right', newWidth, false);
        } else {
            sidebar.style.width = newWidth + 'px';
        }
        updateResizerPosition(currentResizer, sidebar);
    });

    document.addEventListener('mouseup', function() {
        if (isResizing) {
            isResizing = false;
            if (currentResizer) {
                const sidebar = document.getElementById(
                    currentResizer.id === 'resizer-left' ? 'sidebar-left' : 'sidebar-right'
                );
                if (sidebar) {
                    updateResizerPosition(currentResizer, sidebar);
                }
                currentResizer.classList.remove('resizing');
            }
            currentResizer = null;
            document.body.style.cursor = '';
            if (window.gitbookSettings) {
                window.gitbookSettings.persist();
            }
        }
    });

    // Initialize resizers
    initResizer('resizer-left', 'sidebar-left', true);
    initResizer('resizer-right', 'sidebar-right', false);

    // Update positions periodically to handle any layout changes
    // Use a longer interval to reduce unnecessary calculations
    setInterval(function() {
        if (!isResizing) {
            const leftResizer = document.getElementById('resizer-left');
            const leftSidebar = document.getElementById('sidebar-left');
            if (leftResizer && leftSidebar) {
                updateResizerPosition(leftResizer, leftSidebar);
            }
            const rightResizer = document.getElementById('resizer-right');
            const rightSidebar = document.getElementById('sidebar-right');
            if (rightResizer && rightSidebar) {
                updateResizerPosition(rightResizer, rightSidebar);
            }
        }
    }, 500);
})();

// Navigation tree link handling (partial page load)
(function() {
    // Remember the scroll position of each chapter, so switching chapters and
    // coming back resumes where the reader left off. Unvisited chapters open
    // at the top. Kept in sessionStorage: one tab's reading session, cleared
    // when the tab is closed.
    const SCROLL_STORAGE_KEY = 'gitbook.scrollPositions';
    const scrollPositions = (function() {
        try {
            return JSON.parse(sessionStorage.getItem(SCROLL_STORAGE_KEY)) || {};
        } catch (e) {
            return {};
        }
    })();
    let scrollKey = normalizePath(window.location.pathname);
    let scrollSaveQueued = false;

    function normalizePath(path) {
        if (!path) return '/';
        return path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path;
    }

    function scrollMemoryEnabled() {
        return !window.gitbookSettings ||
            typeof window.gitbookSettings.isScrollMemoryEnabled !== 'function' ||
            window.gitbookSettings.isScrollMemoryEnabled();
    }

    function persistScrollPositions() {
        try {
            sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify(scrollPositions));
        } catch (e) {}
    }

    function saveScrollPosition() {
        if (!scrollMemoryEnabled()) return;
        const contentArea = document.getElementById('main-content');
        if (!contentArea) return;
        scrollPositions[scrollKey] = contentArea.scrollTop;
        persistScrollPositions();
    }

    function queueSaveScrollPosition() {
        if (scrollSaveQueued || !scrollMemoryEnabled()) return;
        scrollSaveQueued = true;
        requestAnimationFrame(function() {
            scrollSaveQueued = false;
            saveScrollPosition();
        });
    }

    // Scroll a freshly loaded chapter to its remembered position, or to the
    // top if the reader has not been there before or has scroll memory off.
    function restoreScrollPosition(path) {
        const contentArea = document.getElementById('main-content');
        if (!contentArea) return;
        if (!scrollMemoryEnabled()) {
            contentArea.scrollTop = 0;
            return;
        }
        const saved = scrollPositions[normalizePath(path)];
        const maxScroll = Math.max(0, contentArea.scrollHeight - contentArea.clientHeight);
        contentArea.scrollTop = saved ? Math.min(saved, maxScroll) : 0;
    }

    // Called when the reader turns scroll memory off or resets settings
    window.gitbookClearScrollMemory = function() {
        Object.keys(scrollPositions).forEach(function(key) {
            delete scrollPositions[key];
        });
        persistScrollPositions();
    };

    // Listen in the capture phase on document: the TOC scroll spy replaces
    // #main-content with a clone, which would drop a listener bound to it.
    document.addEventListener('scroll', function(e) {
        if (e.target && e.target.id === 'main-content') {
            queueSaveScrollPosition();
        }
    }, { capture: true, passive: true });
    window.addEventListener('pagehide', saveScrollPosition);

    // Expose initNavTreeLinks globally so it can be called after live reload
    window.initNavTreeLinks = function() {
        const navLinks = document.querySelectorAll('.nav-link');
        
        navLinks.forEach((link) => {
            // Remove existing listeners by cloning
            const newLink = link.cloneNode(true);
            link.parentNode.replaceChild(newLink, link);
            
            newLink.addEventListener('click', async function(e) {
                const href = this.getAttribute('href');
                if (!href || href.startsWith('#')) {
                    return; // Allow hash links to work normally
                }
                
                e.preventDefault();
                
                // Don't navigate if clicking the same page
                const currentPath = window.location.pathname;
                if (href === currentPath || href === currentPath + '/') {
                    return;
                }
                
                await loadPage(href);
            });
        });
    };
    
    function splitURL(url) {
        const raw = url || '';
        const hashIndex = raw.indexOf('#');
        const hash = hashIndex >= 0 ? raw.slice(hashIndex) : '';
        let path = hashIndex >= 0 ? raw.slice(0, hashIndex) : raw;
        if (!path) {
            path = window.location.pathname || '/';
        }
        return { path: path, hash: hash };
    }

    function isSamePath(path) {
        const current = window.location.pathname;
        return path === current || path + '/' === current || path === current + '/';
    }

    function scrollContentToHash(hash, behavior) {
        if (!hash) return;
        let id = hash.replace(/^#/, '');
        try {
            id = decodeURIComponent(id);
        } catch (e) {}
        const contentArea = document.getElementById('main-content');
        const target = document.getElementById(id);
        if (!contentArea || !target) return;
        const targetRect = target.getBoundingClientRect();
        const contentRect = contentArea.getBoundingClientRect();
        const offsetTop = targetRect.top - contentRect.top + contentArea.scrollTop;
        const top = Math.max(0, offsetTop - 20);
        if (behavior === 'auto') {
            contentArea.scrollTop = top;
            return;
        }
        contentArea.scrollTo({
            top: top,
            behavior: 'smooth'
        });
    }

    window.gitbookScrollToHash = scrollContentToHash;

    // Load page content without refreshing navtree.
    // opts.pop is set when handling browser back/forward, so history is not pushed again.
    async function loadPage(url, opts) {
        opts = opts || {};
        const parts = splitURL(url);
        const targetPath = parts.path;
        const targetHash = parts.hash;
        const nextURL = targetPath + targetHash;

        if (isSamePath(targetPath) && document.querySelector('.article-content')) {
            if (!opts.pop && (window.location.pathname + window.location.hash) !== nextURL) {
                window.history.pushState({ path: nextURL }, '', nextURL);
            }
            if (targetHash) {
                scrollContentToHash(targetHash, opts.scroll === 'auto' ? 'auto' : undefined);
            }
            notifyGitbookPage();
            return;
        }

        try {
            const contentArea = document.getElementById('main-content');
            if (!contentArea) {
                // Fallback to full page load
                window.location.href = url;
                return;
            }
            
            // Remember where the reader stopped on the current chapter
            saveScrollPosition();
            
            // Show loading indicator
            const indicator = document.getElementById('live-reload-indicator');
            if (indicator) {
                indicator.textContent = '加载中...';
                indicator.style.display = 'block';
                indicator.style.opacity = '1';
            }
            
            // Fetch new page
            const response = await fetch(targetPath, {
                headers: {
                    'Cache-Control': 'no-cache',
                    'Pragma': 'no-cache'
                }
            });
            
            if (!response.ok) {
                throw new Error('Failed to fetch page');
            }
            
            const newHTML = await response.text();
            const parser = new DOMParser();
            const newDoc = parser.parseFromString(newHTML, 'text/html');
            const body = newDoc.body || newDoc.documentElement;
            
            // Extract elements
            const newTitle = body.querySelector('.article-title');
            const newContent = body.querySelector('.article-content');
            const newTOC = body.querySelector('#toc');
            
            if (!newContent) {
                // Fallback to full page load
                window.location.href = nextURL;
                return;
            }
            
            // Update title
            const oldTitle = document.querySelector('.article-title');
            if (oldTitle && newTitle) {
                oldTitle.textContent = newTitle.textContent;
            }
            
            // Update content with fade animation
            const oldContent = document.querySelector('.article-content');
            if (oldContent && newContent) {
                const contentHTML = newContent.innerHTML;
                
                // Fade out
                oldContent.style.transition = 'opacity 0.2s';
                oldContent.style.opacity = '0';
                
                setTimeout(() => {
                    const currentContent = document.querySelector('.article-content');
                    if (!currentContent) {
                        window.location.href = nextURL;
                        return;
                    }
                    
                    // Replace content
                    currentContent.innerHTML = contentHTML;
                    
                    // Force reflow
                    currentContent.offsetHeight;
                    
                    // Fade in
                    currentContent.style.opacity = '1';
                    
                    // Update TOC
                    const oldTOC = document.getElementById('toc');
                    if (oldTOC && newTOC) {
                        oldTOC.innerHTML = newTOC.innerHTML;
                    }
                    
                    // Update active state in navtree (without refreshing the whole tree)
                    updateNavTreeActiveState(targetPath);

                    // Update URL and history
                    if (!opts.pop) {
                        window.history.pushState({ path: nextURL }, '', nextURL);
                    }

                    // From here on, scroll events belong to the new chapter
                    scrollKey = normalizePath(targetPath);
                    if (targetHash) {
                        scrollContentToHash(targetHash, 'auto');
                    } else {
                        restoreScrollPosition(targetPath);
                    }

                    if (newDoc.title) {
                        document.title = newDoc.title;
                    }

                    notifyGitbookPage();
                    
                    // Reinitialize TOC scroll spy and navtree links
                    setTimeout(() => {
                        if (typeof window.initTOCScrollSpy === 'function') {
                            window.initTOCScrollSpy();
                        }
                        // Reinitialize navtree links to ensure event handlers are attached
                        if (typeof window.initNavTreeLinks === 'function') {
                            window.initNavTreeLinks();
                        }
                        // Hide loading indicator
                        const indicator = document.getElementById('live-reload-indicator');
                        if (indicator) {
                            indicator.style.opacity = '0';
                            setTimeout(() => {
                                indicator.style.display = 'none';
                            }, 300);
                        }
                    }, 50);
                }, 200);
            }
        } catch (error) {
            console.error('Failed to load page:', error);
            // Fallback to full page load
            window.location.href = nextURL;
        }
    }
    
    // Update active state in navtree without refreshing the whole tree
    function updateNavTreeActiveState(currentUrl) {
        const navLinks = document.querySelectorAll('.nav-link');
        const currentPath = currentUrl.replace(window.location.origin, '').split('#')[0];
        
        navLinks.forEach((link) => {
            const href = link.getAttribute('href');
            if (href === currentPath || href === currentPath + '/') {
                link.classList.add('active');
            } else {
                link.classList.remove('active');
            }
        });
    }
    
    // Handle browser back/forward buttons
    window.addEventListener('popstate', function(e) {
        const target = (e.state && e.state.path) || (window.location.pathname + window.location.hash);
        loadPage(target, { pop: true });
    });

    window.gitbookLoadPage = loadPage;

    // Initialize on page load
    window.initNavTreeLinks();
    if (window.location.hash) {
        requestAnimationFrame(function() {
            scrollContentToHash(window.location.hash);
        });
    } else {
        // On a full reload (or back/forward without SPA state), resume where
        // the reader stopped. A fresh navigation starts at the top.
        const navEntry = performance.getEntriesByType && performance.getEntriesByType('navigation')[0];
        const resume = navEntry && (navEntry.type === 'reload' || navEntry.type === 'back_forward');
        if (resume) {
            requestAnimationFrame(function() {
                restoreScrollPosition(window.location.pathname);
            });
        }
    }
})();

// TOC scroll spy
(function() {
    const tocLinks = document.querySelectorAll('.toc-link');
    const headings = document.querySelectorAll('.article-content h1, .article-content h2, .article-content h3, .article-content h4');
    const contentArea = document.getElementById('main-content');

    if (tocLinks.length === 0 || headings.length === 0 || !contentArea) return;

    function updateActiveTOC() {
        let current = '';
        // Get scroll position of the content area, not the window
        const scrollPos = contentArea.scrollTop + 100;

        headings.forEach((heading) => {
            // Calculate position relative to the content area
            const headingRect = heading.getBoundingClientRect();
            const contentRect = contentArea.getBoundingClientRect();
            const relativeTop = headingRect.top - contentRect.top + contentArea.scrollTop;
            const id = heading.id;
            
            if (relativeTop <= scrollPos) {
                current = id;
            }
        });

        tocLinks.forEach((link) => {
            link.classList.remove('active');
            if (link.getAttribute('href') === '#' + current) {
                link.classList.add('active');
            }
        });
    }

    // Add scroll event listener to content area instead of window
    contentArea.addEventListener('scroll', updateActiveTOC);
    updateActiveTOC();

    // Smooth scroll for TOC links - scroll within content area
    tocLinks.forEach((link) => {
        link.addEventListener('click', function(e) {
            e.preventDefault();
            const targetId = this.getAttribute('href').substring(1);
            const target = document.getElementById(targetId);
            if (target && contentArea) {
                // Calculate the position of target relative to content area
                const targetRect = target.getBoundingClientRect();
                const contentRect = contentArea.getBoundingClientRect();
                const offsetTop = targetRect.top - contentRect.top + contentArea.scrollTop;
                
                // Smooth scroll the content area to the target position
                contentArea.scrollTo({
                    top: offsetTop - 20, // Add a small offset for better visibility
                    behavior: 'smooth'
                });
            }
        });
    });
})();

// Live Reload functionality
(function() {
    // Check if we're in development mode (has WebSocket support)
    const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${wsProtocol}//${window.location.host}/ws`;
    
    let ws = null;
    let reconnectTimer = null;
    let isReloading = false;
    let reloadDebounceTimer = null;

    // Create loading indicator
    function createLoadingIndicator() {
        let indicator = document.getElementById('live-reload-indicator');
        if (!indicator) {
            indicator = document.createElement('div');
            indicator.id = 'live-reload-indicator';
            indicator.style.cssText = `
                position: fixed;
                top: 20px;
                right: 20px;
                background: #4CAF50;
                color: white;
                padding: 10px 20px;
                border-radius: 4px;
                box-shadow: 0 2px 8px rgba(0,0,0,0.2);
                z-index: 10000;
                font-size: 14px;
                display: none;
                transition: opacity 0.3s;
            `;
            document.body.appendChild(indicator);
        }
        return indicator;
    }

    function showIndicator(message, type = 'info') {
        const indicator = createLoadingIndicator();
        indicator.textContent = message;
        indicator.style.display = 'block';
        indicator.style.background = type === 'error' ? '#f44336' : type === 'success' ? '#4CAF50' : '#2196F3';
        indicator.style.opacity = '1';
    }

    function hideIndicator() {
        const indicator = document.getElementById('live-reload-indicator');
        if (indicator) {
            indicator.style.opacity = '0';
            setTimeout(() => {
                indicator.style.display = 'none';
            }, 300);
        }
    }

    // Connect to WebSocket
    function connect() {
        try {
            ws = new WebSocket(wsUrl);
            
            ws.onopen = function() {
                console.log('Live reload connected');
                hideIndicator();
            };

            ws.onmessage = function(event) {
                try {
                    const message = JSON.parse(event.data);
                    handleMessage(message);
                } catch (e) {
                    console.error('Failed to parse message:', e);
                }
            };

            ws.onerror = function(error) {
                console.error('WebSocket error:', error);
            };

            ws.onclose = function() {
                console.log('Live reload disconnected, reconnecting...');
                ws = null;
                // Reconnect after 1 second
                reconnectTimer = setTimeout(connect, 1000);
            };
        } catch (e) {
            // WebSocket not available, silently fail
            console.log('WebSocket not available, live reload disabled');
        }
    }

    // Handle WebSocket messages
    function handleMessage(message) {
        switch (message.type) {
            case 'connected':
                console.log('Live reload ready');
                break;
            case 'rebuild_start':
                showIndicator('正在重建...', 'info');
                break;
            case 'rebuild_complete':
                showIndicator('重建完成', 'success');
                // Debounce reload to avoid multiple rapid reloads
                if (reloadDebounceTimer) {
                    clearTimeout(reloadDebounceTimer);
                }
                reloadDebounceTimer = setTimeout(() => {
                    reloadPage(message.path);
                }, 100);
                break;
            case 'rebuild_error':
                showIndicator('重建失败: ' + message.message, 'error');
                setTimeout(hideIndicator, 3000);
                break;
        }
    }

    // Reload page content (partial reload)
    async function reloadPage(changedPath) {
        if (isReloading) return;
        isReloading = true;

        try {
            const contentArea = document.getElementById('main-content');
            if (!contentArea) {
                // Fallback to full reload
                window.location.reload();
                return;
            }

            // Save current state
            const scrollTop = contentArea.scrollTop;
            const currentUrl = window.location.href;

            // Fetch new page content
            const response = await fetch(currentUrl, {
                headers: {
                    'Cache-Control': 'no-cache',
                    'Pragma': 'no-cache'
                }
            });

            if (!response.ok) {
                throw new Error('Failed to fetch new content');
            }

            const newHTML = await response.text();
            if (typeof window.gitbookReloadSearchIndex === 'function') {
                window.gitbookReloadSearchIndex();
            }

            // Parse new HTML using DOMParser to handle full HTML documents
            const parser = new DOMParser();
            const newDoc = parser.parseFromString(newHTML, 'text/html');

            // Extract elements to update from the parsed document body
            // Query from body to ensure we get the correct elements
            const body = newDoc.body || newDoc.documentElement;
            const newTitle = body.querySelector('.article-title');
            const newContent = body.querySelector('.article-content');
            const newTOC = body.querySelector('#toc');
            const newNavTree = body.querySelector('.nav-tree');
            
            console.log('Parsed elements:', {
                hasBody: !!newDoc.body,
                hasTitle: !!newTitle,
                hasContent: !!newContent,
                hasTOC: !!newTOC,
                hasNavTree: !!newNavTree
            });

            // Debug: log if elements are found
            if (!newContent) {
                console.warn('New content element not found, falling back to full reload');
                window.location.reload();
                return;
            }

            // Update title
            const oldTitle = document.querySelector('.article-title');
            if (oldTitle && newTitle) {
                oldTitle.textContent = newTitle.textContent;
            }

            // Update content with fade animation
            const oldContent = document.querySelector('.article-content');
            if (oldContent && newContent) {
                // Store reference to avoid closure issues
                const contentHTML = newContent.innerHTML;
                
                // Debug: check if contentHTML has content
                if (!contentHTML || contentHTML.trim().length === 0) {
                    console.warn('New content is empty, falling back to full reload');
                    window.location.reload();
                    return;
                }
                
                console.log('Updating content, length:', contentHTML.length);
                
                // Fade out
                oldContent.style.transition = 'opacity 0.2s';
                oldContent.style.opacity = '0';

                setTimeout(() => {
                    // Check if oldContent still exists (might have been removed)
                    const currentContent = document.querySelector('.article-content');
                    if (!currentContent) {
                        console.error('Content element removed during update');
                        window.location.reload();
                        return;
                    }

                    console.log('Replacing content, old length:', currentContent.innerHTML.length, 'new length:', contentHTML.length);
                    
                    // Replace content
                    currentContent.innerHTML = contentHTML;
                    
                    // Verify content was updated
                    if (currentContent.innerHTML.length === 0) {
                        console.error('Content update failed: content is empty after update');
                        window.location.reload();
                        return;
                    }
                    
                    // Force reflow to ensure transition works
                    currentContent.offsetHeight;
                    
                    // Fade in
                    currentContent.style.opacity = '1';
                    notifyGitbookPage();
                    console.log('Content updated successfully');

                    // Update TOC after content is updated
                    const oldTOC = document.getElementById('toc');
                    if (oldTOC && newTOC) {
                        oldTOC.innerHTML = newTOC.innerHTML;
                    }

                    // Update navigation active state only (don't refresh the whole navtree)
                    // Only update if structure actually changed (e.g., new chapters added)
                    const oldNavTree = document.querySelector('.nav-tree');
                    if (oldNavTree && newNavTree) {
                        // Check if navigation structure changed by comparing link counts and URLs
                        const oldLinks = oldNavTree.querySelectorAll('.nav-link');
                        const newLinks = newNavTree.querySelectorAll('.nav-link');
                        let structureChanged = oldLinks.length !== newLinks.length;
                        
                        if (!structureChanged) {
                            // Check if URLs match
                            oldLinks.forEach((oldLink, index) => {
                                if (index < newLinks.length) {
                                    if (oldLink.getAttribute('href') !== newLinks[index].getAttribute('href')) {
                                        structureChanged = true;
                                    }
                                }
                            });
                        }
                        
                        if (structureChanged) {
                            // Only update if structure changed (e.g., new chapters)
                            oldNavTree.innerHTML = newNavTree.innerHTML;
                            // Reinitialize navtree link handlers
                            if (typeof window.initNavTreeLinks === 'function') {
                                window.initNavTreeLinks();
                            }
                        } else {
                            // Just update active state
                            const currentPath = window.location.pathname;
                            const oldLinksAfter = oldNavTree.querySelectorAll('.nav-link');
                            oldLinksAfter.forEach((link) => {
                                const href = link.getAttribute('href');
                                if (href === currentPath || href === currentPath + '/') {
                                    link.classList.add('active');
                                } else {
                                    link.classList.remove('active');
                                }
                            });
                        }
                    }

                    // Restore scroll position after content is fully updated and rendered
                    // Use multiple requestAnimationFrame and setTimeout to ensure DOM is fully rendered
                    const restoreScroll = () => {
                        const updatedContentArea = document.getElementById('main-content');
                        if (!updatedContentArea) {
                            console.warn('Content area not found for scroll restoration');
                            isReloading = false;
                            hideIndicator();
                            return;
                        }

                        // Calculate max scroll position
                        const maxScroll = updatedContentArea.scrollHeight - updatedContentArea.clientHeight;
                        // Restore scroll position, but don't exceed max scroll
                        const targetScroll = Math.min(scrollTop, maxScroll);
                        
                        // Use scrollTo for better compatibility
                        updatedContentArea.scrollTo({
                            top: targetScroll,
                            behavior: 'auto' // Use 'auto' instead of 'smooth' for instant scroll
                        });
                        
                        // Also set scrollTop directly as fallback
                        updatedContentArea.scrollTop = targetScroll;
                        
                        // Verify scroll position was set and ensure it sticks
                        setTimeout(() => {
                            const actualScroll = updatedContentArea.scrollTop;
                            if (Math.abs(actualScroll - targetScroll) > 1) {
                                console.warn('Scroll position mismatch, retrying...', {
                                    target: targetScroll,
                                    actual: actualScroll,
                                    scrollHeight: updatedContentArea.scrollHeight,
                                    clientHeight: updatedContentArea.clientHeight
                                });
                                // Retry once more
                                updatedContentArea.scrollTop = targetScroll;
                                updatedContentArea.scrollTo({ top: targetScroll, behavior: 'auto' });
                            } else {
                                console.log('Scroll position restored successfully:', actualScroll);
                            }
                            
                            // Force scroll position one more time to ensure it's set
                            updatedContentArea.scrollTop = targetScroll;
                            
                            // Reinitialize TOC scroll spy AFTER scroll position is restored
                            // Pass the target scroll position to ensure it's preserved
                            if (oldTOC && newTOC) {
                                // Delay initTOCScrollSpy to ensure scroll position is fully applied
                                setTimeout(() => {
                                    initTOCScrollSpy(targetScroll);
                                }, 10);
                            } else {
                                isReloading = false;
                                hideIndicator();
                            }
                        }, 50);
                    };

                    // Use requestAnimationFrame to ensure DOM is rendered, then add a small delay
                    requestAnimationFrame(() => {
                        requestAnimationFrame(() => {
                            // Add a small delay to ensure content is fully laid out
                            setTimeout(restoreScroll, 50);
                        });
                    });
                }, 200);
            } else {
                console.warn('Content update failed:', { oldContent: !!oldContent, newContent: !!newContent });
                // Fallback to full reload if content elements not found
                window.location.reload();
                return;
            }

        } catch (error) {
            console.error('Failed to reload page:', error);
            // Fallback to full reload
            window.location.reload();
        }
    }

    // Reinitialize TOC scroll spy after content update
    // scrollPosition: optional scroll position to restore after replacing element
    // Expose globally so it can be called from navtree link handler
    window.initTOCScrollSpy = function(scrollPosition) {
        // Wait a bit for DOM to update
        setTimeout(() => {
            const tocLinks = document.querySelectorAll('.toc-link');
            const headings = document.querySelectorAll('.article-content h1, .article-content h2, .article-content h3, .article-content h4');
            const contentArea = document.getElementById('main-content');

            if (tocLinks.length === 0 || headings.length === 0 || !contentArea) {
                if (scrollPosition !== undefined) {
                    isReloading = false;
                    hideIndicator();
                }
                return;
            }

            // Use provided scroll position, or save current scroll position
            const savedScrollTop = scrollPosition !== undefined ? scrollPosition : contentArea.scrollTop;
            console.log('initTOCScrollSpy: saving scroll position', savedScrollTop);

            // Remove existing scroll listener by cloning the element (removes all listeners)
            const newContentArea = contentArea.cloneNode(true);
            contentArea.parentNode.replaceChild(newContentArea, contentArea);
            
            // Restore scroll position after replacing element
            // Use both scrollTo and scrollTop for maximum compatibility
            newContentArea.scrollTo({ top: savedScrollTop, behavior: 'auto' });
            newContentArea.scrollTop = savedScrollTop;
            
            // Force a reflow to ensure scroll position is applied
            newContentArea.offsetHeight;
            
            // Verify scroll position was restored with multiple attempts
            const verifyScroll = () => {
                const actualScroll = newContentArea.scrollTop;
                if (Math.abs(actualScroll - savedScrollTop) > 1) {
                    console.warn('initTOCScrollSpy: scroll position mismatch, retrying...', {
                        target: savedScrollTop,
                        actual: actualScroll,
                        scrollHeight: newContentArea.scrollHeight,
                        clientHeight: newContentArea.clientHeight
                    });
                    // Retry with both methods
                    newContentArea.scrollTop = savedScrollTop;
                    newContentArea.scrollTo({ top: savedScrollTop, behavior: 'auto' });
                    // Force reflow again
                    newContentArea.offsetHeight;
                } else {
                    console.log('initTOCScrollSpy: scroll position restored successfully:', actualScroll);
                }
            };
            
            // Verify immediately and after a delay
            verifyScroll();
            requestAnimationFrame(() => {
                verifyScroll();
                // Mark reloading as complete if we were restoring scroll position
                if (scrollPosition !== undefined) {
                    setTimeout(() => {
                        isReloading = false;
                        hideIndicator();
                    }, 10);
                }
            });

            // Re-query elements after DOM update
            const newTocLinks = document.querySelectorAll('.toc-link');
            const newHeadings = document.querySelectorAll('.article-content h1, .article-content h2, .article-content h3, .article-content h4');

            function updateActiveTOC() {
                let current = '';
                const scrollPos = newContentArea.scrollTop + 100;

                newHeadings.forEach((heading) => {
                    const headingRect = heading.getBoundingClientRect();
                    const contentRect = newContentArea.getBoundingClientRect();
                    const relativeTop = headingRect.top - contentRect.top + newContentArea.scrollTop;
                    const id = heading.id;
                    
                    if (relativeTop <= scrollPos) {
                        current = id;
                    }
                });

                newTocLinks.forEach((link) => {
                    link.classList.remove('active');
                    if (link.getAttribute('href') === '#' + current) {
                        link.classList.add('active');
                    }
                });
            }

            newContentArea.addEventListener('scroll', updateActiveTOC);
            updateActiveTOC();

            // Reinitialize smooth scroll for TOC links
            newTocLinks.forEach((link) => {
                link.addEventListener('click', function(e) {
                    e.preventDefault();
                    const targetId = this.getAttribute('href').substring(1);
                    const target = document.getElementById(targetId);
                    if (target && newContentArea) {
                        const targetRect = target.getBoundingClientRect();
                        const contentRect = newContentArea.getBoundingClientRect();
                        const offsetTop = targetRect.top - contentRect.top + newContentArea.scrollTop;
                        
                        newContentArea.scrollTo({
                            top: offsetTop - 20,
                            behavior: 'smooth'
                        });
                    }
                });
            });
        }, 100);
    }

    // Initialize connection
    connect();

    // Cleanup on page unload
    window.addEventListener('beforeunload', function() {
        if (ws) {
            ws.close();
        }
        if (reconnectTimer) {
            clearTimeout(reconnectTimer);
        }
        if (reloadDebounceTimer) {
            clearTimeout(reloadDebounceTimer);
        }
    });
})();

// 滚动条显示控制：仅在滚动或悬停时显示
(function() {
    function initScrollbarVisibility(element) {
        if (!element || element.hasAttribute('data-scroll-init')) return;
        element.setAttribute('data-scroll-init', 'true');
        
        let scrollTimeout;
        
        element.addEventListener('scroll', function() {
            // 滚动时添加类
            element.classList.add('scrolling');
            
            // 清除之前的定时器
            clearTimeout(scrollTimeout);
            
            // 滚动停止后移除类
            scrollTimeout = setTimeout(function() {
                element.classList.remove('scrolling');
            }, 500);
        });
    }
    
    // 初始化所有可滚动元素
    function initAllScrollbars() {
        document.querySelectorAll('.sidebar-scroll, #main-content').forEach(function(element) {
            initScrollbarVisibility(element);
        });
    }
    
    // 页面加载时初始化
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', initAllScrollbars);
    } else {
        initAllScrollbars();
    }
    
    // 监听页面内容更新（用于动态加载的内容）
    const observer = new MutationObserver(function(mutations) {
        mutations.forEach(function(mutation) {
            if (mutation.addedNodes.length) {
                document.querySelectorAll('.sidebar-scroll:not([data-scroll-init]), #main-content:not([data-scroll-init])').forEach(function(element) {
                    initScrollbarVisibility(element);
                });
            }
        });
    });
    
    observer.observe(document.body, {
        childList: true,
        subtree: true
    });
})();


// PlantUML / D2 源码复制（实验特性）：事件委托，兼容热重载替换后的 DOM
(function() {
    function copyText(text) {
        if (navigator.clipboard && window.isSecureContext) {
            return navigator.clipboard.writeText(text);
        }
        return new Promise(function(resolve, reject) {
            var textarea = document.createElement('textarea');
            textarea.value = text;
            textarea.setAttribute('readonly', '');
            textarea.style.position = 'fixed';
            textarea.style.top = '-1000px';
            document.body.appendChild(textarea);
            textarea.select();
            try {
                if (document.execCommand('copy')) {
                    resolve();
                } else {
                    reject(new Error('copy failed'));
                }
            } catch (e) {
                reject(e);
            }
            document.body.removeChild(textarea);
        });
    }

    document.addEventListener('click', function(event) {
        var toggle = event.target.closest && event.target.closest('.plantuml-source-toggle, .d2-source-toggle');
        if (toggle) {
            var figure = toggle.closest('.plantuml-block, .d2-block');
            var panel = figure && figure.querySelector('.plantuml-source-panel, .d2-source-panel');
            if (!panel) return;
            var willShow = panel.hidden;
            panel.hidden = !willShow;
            toggle.setAttribute('aria-expanded', willShow ? 'true' : 'false');
            toggle.textContent = willShow ? '收起源码' : '查看源码';
            return;
        }

        var btn = event.target.closest && event.target.closest('.plantuml-copy, .d2-copy');
        if (!btn) return;
        var block = btn.closest('.plantuml-block, .d2-block');
        var code = block && block.querySelector('pre code');
        if (!code) return;

        var original = btn.textContent;
        copyText(code.textContent).then(function() {
            btn.textContent = '已复制';
            setTimeout(function() { btn.textContent = original; }, 1500);
        }).catch(function() {
            btn.textContent = '复制失败';
            setTimeout(function() { btn.textContent = original; }, 1500);
        });
    });
})();
