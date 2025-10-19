import os

def analyze_folder_size(folder_path: str):
    file_sizes = []

    for root, _, files in os.walk(folder_path):
        for file in files:
            file_path = os.path.join(root, file)
            try:
                size = os.path.getsize(file_path)
                file_sizes.append(size)
            except OSError:
                continue

    if not file_sizes:
        print("No files in the directory")
        return

    max_size = max(file_sizes)
    avg_size = sum(file_sizes) / len(file_sizes)

    print(f"Number of files: {len(file_sizes)}")
    print(f"Max file size: {max_size / (1024 * 1024):.2f} MB")
    print(f"Average file size: {avg_size / (1024 * 1024):.2f} MB")

# 사용 예시
if __name__ == "__main__":
    dirs = ['compressed', 'uncompressed']
    
    for dir in dirs:
        folder_root = f'./static/phil9/frames/{dir}'
        for i in range(4):
            target_folder = f'{folder_root}/{i}'
            print(f'For directory: {target_folder}')
            analyze_folder_size(target_folder)