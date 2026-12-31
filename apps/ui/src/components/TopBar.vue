<script>
import AccountPanel from './account/AccountPanel.vue'
import TerminalPanel from './logsAndTerminal/TerminalPanel.vue'
import { mixin } from '@/mixins/mixin'

export default {
  name: 'TopBar',
  components: {
    AccountPanel,
  },
  mixins: [mixin],
  data() {
    return {
      updateAvailable: false,
    }
  },
  computed: {
    sidebarIcon() {
      return this.$store.state.sidebarOpen ? 'close-outline' : 'menu-outline'
    },
    sidebarIconLabel() {
      return this.$store.state.sidebarOpen ? this.$t('Hide Sidebar') : this.$t('Show SideBar')
    },
  },
  mounted() {
    this.checkVersion()
    this.getUserInfo()
    this.getHardwareInfo()
  },

  methods: {
    /**
     * Open the settings page, the only place for settings.
     */
    showSettings() {
      this.$messageBus('dashboardsetting')
      this.$router.push('/settings')
    },

    showSideBar() {
      this.$store.commit('TOOGLE_SIDEBAR_STATE')
    },

    /**
     * Other screens read the CPU architecture from localStorage.
     */
    getHardwareInfo() {
      this.$api.sys.hardwareInfo().then((res) => {
        if (res.data.success === 200) {
          localStorage.setItem('arch', res.data.data.arch || '')
        }
      }).catch(error => console.error(error))
    },

    checkVersion() {
      this.$api.sys.getVersion().then((res) => {
        if (res.data.success === 200) {
          this.updateAvailable = res.data.data.need_update
          if (this.updateAvailable) {
            this.$messageBus('dashboardsetting_versionavailable_show', true.toString())
          }
        }
      }).catch(error => console.error(error))
    },

    async getUserInfo() {
      this.$store.commit('SET_SIDEBAR_CLOSE')
      if (this.$store.state.user.id === 0) {
        try {
          const userRes = await this.$api.users.getUserInfo()
          this.$store.commit('SET_USER', userRes.data.data)
        }
        catch (error) {
          console.error(error)
        }
      }
    },

    showTerminalPanel() {
      this.$messageBus('terminallogs')
      this.$store.commit('SET_SIDEBAR_CLOSE')
      this.$buefy.modal.open({
        parent: this,
        component: TerminalPanel,
        hasModalCard: true,
        customClass: 'terminal-modal',
        trapFocus: true,
        canCancel: [],
        scroll: 'keep',
        animation: 'zoom-in',
      })
    },
  },
}
</script>

<template>
  <div class="navbar top-bar is-flex is-align-items-center _fixed-height">
    <div class="navbar-brand ml-4 _fixed-height">
      <!-- SideBar Button Start -->
      <div id="sidebar-btn" class="is-flex is-align-items-center navbar-item">
        <b-tooltip
          :active="!$store.state.isMobile"
          :label="sidebarIconLabel"
          position="is-right"
          type="is-dark"
        >
          <button class="bar-button" type="button" :aria-label="sidebarIconLabel" :aria-expanded="$store.state.sidebarOpen ? 'true' : 'false'" @click="showSideBar">
            <b-icon :icon="sidebarIcon" class="picon" pack="casa" size="is-20" />
          </button>
        </b-tooltip>
      </div>
      <!-- SideBar Button Start -->

      <!-- Account Dropmenu Start -->
      <b-dropdown
        animation="fade1"
        aria-role="dialog"
        class="navbar-item"
        :close-on-click="true"
        :trigger-tabindex="-1"
        @active-change="getUserInfo"
      >
        <template #trigger>
          <b-tooltip
            :active="!$store.state.isMobile"
            :label="$t('Account')"
            position="is-right"
            type="is-dark"
            @click.native="$messageBus('account_setting')"
          >
            <button class="bar-button" type="button" :aria-label="$t('Account')">
              <b-icon class="picon" icon="account-outline" pack="casa" size="is-20" />
            </button>
          </b-tooltip>
        </template>

        <b-dropdown-item :focusable="false" aria-role="menu-item" class="p-0" custom>
          <AccountPanel />
        </b-dropdown-item>
      </b-dropdown>
      <!-- Account Dropmenu End -->

      <!-- Terminal  Start -->
      <div class="is-flex is-align-items-center ml-3 _fixed-height">
        <b-tooltip
          :active="!$store.state.isMobile"
          :label="$t('Terminal & Logs')"
          position="is-right"
          type="is-dark"
        >
          <button class="bar-button" type="button" :aria-label="$t('Terminal & Logs')" @click="showTerminalPanel">
            <b-icon class="picon" icon="terminal-outline" pack="casa" size="is-20" />
          </button>
        </b-tooltip>
      </div>
      <!-- Terminal  End -->

      <!-- Settings Start -->
      <div class="is-flex is-align-items-center ml-4 _fixed-height">
        <b-tooltip
          :active="!$store.state.isMobile"
          :label="$t('Settings')"
          position="is-right"
          type="is-dark"
        >
          <button
            id="settings-btn"
            class="bar-button"
            type="button"
            :aria-label="updateAvailable ? `${$t('Settings')}: ${$t('A new version is available!')}` : $t('Settings')"
            @click="showSettings"
          >
            <b-icon :class="{ 'update-icon-dot': updateAvailable }" class="picon" icon="cog-outline" size="is-20" />
          </button>
        </b-tooltip>
      </div>
      <!-- Settings End -->
    </div>

    <div class="navbar-menu">
      <div class="navbar-end mr-3">
        <!-- <b-icon pack="far" icon="comment-alt"></b-icon> -->
      </div>
    </div>
  </div>
</template>

<style lang="scss">
._is-large {
	// bulma 3rem;
	//height: 2.5rem;
	padding-bottom: 0.625rem;
	padding-top: 0.625rem;
}

._box {
	height: 2.5rem;
}

._is-normal {
	font-family: $family-sans-serif;
	font-size: 0.875rem;
	font-weight: 400;
	line-height: 1.25rem;
	letter-spacing: 0em;
	text-align: left;
}

._fixed-height {
	height: 2.75rem;
	min-height: 2.75rem;
}

.bar-button {
	display: flex;
	align-items: center;
	justify-content: center;
	height: 1.5rem;
	padding: 0;
	border: 0;
	border-radius: 4px;
	background: none;
	cursor: pointer;
}

.top-bar {
	position: relative;
	z-index: 20;
	height: 2.75rem;
	background: rgba(255, 255, 255, 1);

	.navbar-brand {
		margin-left: 1.25rem;

		.picon {
			cursor: pointer;
		}

		.navbar-item {
			height: 2.75rem;
			padding: 0.75rem 0.75rem 0.5rem;

			.icon {
				&:only-child {
					margin-left: 0;
					margin-right: 0;
				}
			}
		}

		.dropdown + .dropdown {
			margin-left: 0;
		}

		.dropdown-trigger,
		.tooltip-trigger {
			height: 1.5rem;
		}

		.dropdown-menu {
			margin-top: 0.5rem;
			min-width: 22.5rem;

			.dropdown-content {
				background: rgba(255, 255, 255, 1);
				border-radius: 10px;

				.dropdown-item {
					padding: 0.875rem 1.25rem;
					text-align: left;

					.item {
						height: 2rem;
					}
				}
			}
		}
	}

	.field {
		line-height: 1rem;
	}

	.switch {
		&.is-flex-direction-row-reverse {
			.control-label {
				padding-left: 0;
				padding-right: calc(0.75em - 1px);
			}
		}

		// TODO: remove this when the switch to be component.
		&._small input[type="checkbox"] {
			& + .check {
				width: 2.286em;
				height: 1.429em;
				padding: 0;

				&::before {
					width: 1.143em;
					height: 1.143em;
					margin-left: 2px;
					margin-right: 2px;
				}
			}

			&:checked + .check {
				&::before {
					transform: translate3d(80%, 0, 0);
				}
			}
		}
	}

	.button {
		&.is-small {
			height: 2em;
		}
	}

	.icon {
		color: rgb(74, 74, 74);
	}
}

.update-icon-dot {
	position: relative;

	&::after {
		content: "";
		position: absolute;
		width: 0.5rem;
		height: 0.5rem;
		border-radius: 50%;
		background-color: $danger;
		right: 0;
		top: 0;
	}
}

#sidebar-btn {
	display: none !important;
}

@media screen and (max-width: 480px) {
	#sidebar-btn {
		display: flex !important;
	}
}

@media (prefers-color-scheme: dark) {
	.top-bar {
		background: rgba(53, 54, 58, 1);

		.picon {
			color: #fff;
		}
	}
}

// TODO
._is-normal {
	/* Text 400Regular/Text03 */
	font-family: $family-sans-serif;
	font-style: normal;
	font-weight: 400;
	font-size: 0.875rem;
	line-height: 1.25rem;
	/* or 143% */
	font-feature-settings: "pnum" on, "lnum" on;
}

._modal {
	.modal-content {
		border-radius: 0.625rem;

		.message {
			margin-bottom: 0rem;
			border-radius: 0rem;

			.message-header {
				background: hsla(0, 0%, 100%, 1);
				border-bottom: 1px solid hsla(208, 16%, 94%, 1);
				//margin-top: 1.25rem;
				//margin-left: 1.5rem;
				padding: 1.25rem 1.5rem 0.75rem 1.5rem;

				> div {
					display: flex;
					//align-items: center;
					justify-content: center;
					vertical-align: middle;

					color: hsla(208, 20%, 20%, 1);

					font-family: $family-sans-serif;
					font-size: 1rem;
					font-weight: 500;
					line-height: 1.5rem;
					letter-spacing: 0em;
					text-align: left;
					font-feature-settings: "pnum" on, "lnum" on;

					.is-24x24 {
						width: 1.5rem;
						height: 1.5rem;
					}
				}

				> button {
					width: 1.5rem;
					height: 1.5rem;
					max-height: 1.5rem;
					max-width: 1.5rem;
					min-height: 1.5rem;
					min-width: 1.5rem;
					display: none;
				}
			}

			.message-body {
				background: hsla(0, 0%, 100%, 1);
				padding-top: 1rem;
				padding-bottom: 1rem;
			}
		}

		footer {
			border: 1px solid hsla(208, 16%, 94%, 1);

			button {
				border-radius: 0.875rem;
				border: none;
				color: hsla(0, 0%, 100%, 1);
				height: 2rem;

				img {
					width: 1.25rem;
					height: 1.25rem;
				}
			}
		}
	}
}
</style>
