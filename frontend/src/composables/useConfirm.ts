import { ref } from "vue";

interface ConfirmOptions {
  title?: string;
  message: string;
  confirmText?: string;
  cancelText?: string;
  variant?: "danger" | "warning" | "info";
  onConfirm: () => Promise<void> | void;
  // Another way to go ahead, beside the main one.
  alternative?: { text: string; onConfirm: () => Promise<void> | void };
}

const showConfirmModal = ref(false);
const confirmOptions = ref<ConfirmOptions>({
  message: "",
  onConfirm: () => {},
});
const isConfirmLoading = ref(false);

export function useConfirm() {
  const confirm = async (options: ConfirmOptions) => {
    return new Promise<boolean>((resolve) => {
      confirmOptions.value = options;
      showConfirmModal.value = true;

      const run = async (action: () => Promise<void> | void) => {
        try {
          isConfirmLoading.value = true;
          await action();
          showConfirmModal.value = false;
          resolve(true);
        } catch (error) {
          console.error("Confirm action failed:", error);
          throw error;
        } finally {
          isConfirmLoading.value = false;
        }
      };

      const handleCancel = () => {
        showConfirmModal.value = false;
        resolve(false);
      };

      // Store handlers for component to call
      (confirmOptions.value as any)._handleConfirm = () =>
        run(options.onConfirm);
      (confirmOptions.value as any)._handleAlternative = () =>
        options.alternative && run(options.alternative.onConfirm);
      (confirmOptions.value as any)._handleCancel = handleCancel;
    });
  };

  return {
    confirm,
    showConfirmModal,
    confirmOptions,
    isConfirmLoading,
  };
}
